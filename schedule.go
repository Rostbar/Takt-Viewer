package main

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

type Point [2]float64

type Station struct {
	Name  string
	Point Point
	Modes []string
}

type Call struct {
	Station, Seq                     int
	StopID                           string
	Arr, Dep                         int
	Live, Skipped, NoBoard, NoAlight bool
	Point                            Point
	Index                            int
}

type Ride struct {
	ID, Line, Mode, Head string
	Calls                []Call
	Trip                 *Trip
	Start                int
}

type Service struct {
	first, last string
	days        [7]bool
	exceptions  map[string]bool
}

func (s *Service) active(date string, weekday time.Weekday) bool {
	if flag, ok := s.exceptions[date]; ok {
		return flag
	}
	return s.first <= date && date <= s.last && s.days[weekday]
}

type Platform struct {
	id, group, name string
	pos             Point
	station         int
	inCity          bool
}

type Timing struct {
	stop              *Platform
	arr, dep          int32
	seq               uint16
	noBoard, noAlight bool
}

type Route struct {
	id, line, mode string
}

type Path struct {
	points  []Point
	indices []int
}

type Trip struct {
	id, head, shape string
	route           Route
	service         *Service
	times           []Timing
	path            *Path
}

type Network struct {
	realtime atomic.Pointer[Realtime]
	stations []Station
	trips    []*Trip
	version  string
}

type archive map[string]*zip.File

// Resolve column names once. The column order can change between releases.
func (a archive) read(name, fields string, consume func([]string)) error {
	file := a[name+".txt"]
	if file == nil {
		return fmt.Errorf("%s.txt fehlt", name)
	}
	stream, err := file.Open()
	if err != nil {
		return err
	}
	defer stream.Close()
	reader := csv.NewReader(stream)
	reader.ReuseRecord = true
	header, err := reader.Read()
	if err != nil {
		return err
	}
	names := strings.Fields(fields)
	columns := make([]int, len(names))
	values := make([]string, len(names))
	for i, key := range names {
		columns[i] = slices.Index(header, key)
		if columns[i] < 0 {
			return fmt.Errorf("%s: %s fehlt", name, key)
		}
	}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for i, col := range columns {
			values[i] = row[col]
		}
		consume(values)
	}
}

func number(s string) int {
	value, _ := strconv.Atoi(s)
	return value
}

func seconds(s string) int32 {
	if len(s) < 7 {
		return -1
	}
	n := len(s)
	return int32(number(s[:n-6])*3600 + number(s[n-5:n-3])*60 + number(s[n-2:]))
}

func point(lat, lon string) Point {
	x, _ := strconv.ParseFloat(lat, 64)
	y, _ := strconv.ParseFloat(lon, 64)
	return Point{x, y}
}

func cleanName(name string) string {
	name = strings.TrimSuffix(name, " (Berlin)")
	return strings.TrimPrefix(name, "Berlin, ")
}

func (a archive) services() (map[string]*Service, error) {
	services := map[string]*Service{}
	err := a.read("calendar", "service_id start_date end_date sunday monday tuesday wednesday thursday friday saturday", func(r []string) {
		service := &Service{first: r[1], last: r[2]}
		for i := range 7 {
			service.days[i] = r[i+3] == "1"
		}
		services[r[0]] = service
	})
	if err != nil {
		return nil, err
	}
	err = a.read("calendar_dates", "service_id date exception_type", func(r []string) {
		s := services[r[0]]
		if s == nil {
			s = &Service{}
			services[r[0]] = s
		}
		if s.exceptions == nil {
			s.exceptions = map[string]bool{}
		}
		s.exceptions[r[1]] = r[2] == "1"
	})
	return services, err
}

func (a archive) loadTrips() (map[string]*Trip, error) {
	services, err := a.services()
	if err != nil {
		return nil, err
	}
	modes := map[string]string{
		"3": "bus", "700": "bus", "0": "tram", "900": "tram", "1": "u", "400": "u",
		"109": "s", "2": "rail", "100": "rail", "106": "rail",
		"402": "u", "702": "bus", "1200": "ferry",
	}
	routes := map[string]Route{}
	err = a.read("routes", "route_id route_short_name route_type", func(r []string) {
		if mode := modes[r[2]]; mode != "" {
			routes[r[0]] = Route{r[0], r[1], mode}
		}
	})
	if err != nil {
		return nil, err
	}
	trips := make(map[string]*Trip, 270000)
	err = a.read("trips", "trip_id service_id route_id trip_headsign shape_id", func(r []string) {
		service := services[r[1]]
		route, ok := routes[r[2]]
		if service != nil && ok {
			trips[r[0]] = &Trip{id: r[0], head: cleanName(r[3]), shape: r[4], route: route, service: service}
		}
	})
	return trips, err
}

func (a archive) loadTimes(stopPrefix string) ([]*Trip, error) {
	trips, err := a.loadTrips()
	if err != nil {
		return nil, err
	}
	stops := make(map[string]*Platform)
	err = a.read("stops", "stop_id stop_name stop_lat stop_lon parent_station", func(r []string) {
		group := r[4]
		if group == "" {
			parts := strings.SplitN(r[0], ":", 4)
			group = strings.Join(parts[:min(3, len(parts))], ":") + "|" + r[1]
		}
		stops[r[0]] = &Platform{id: r[0], group: group, name: cleanName(r[1]), pos: point(r[2], r[3]), station: -1, inCity: strings.HasPrefix(r[0], stopPrefix)}
	})
	if err != nil {
		return nil, err
	}
	var order []*Trip
	var last *Trip
	err = a.read("stop_times", "trip_id stop_id stop_sequence arrival_time departure_time pickup_type drop_off_type", func(r []string) {
		if last == nil || last.id != r[0] {
			last = trips[r[0]]
		}
		p := stops[r[1]]
		if last == nil || p == nil {
			return
		}
		if len(last.times) == 0 {
			order = append(order, last)
			last.times = make([]Timing, 0, 24)
		}
		arr, dep := seconds(r[3]), seconds(r[4])
		if arr < 0 {
			arr = dep
		}
		if dep < 0 {
			dep = arr
		}
		if arr >= 0 {
			last.times = append(last.times, Timing{p, arr, dep, uint16(number(r[2])), r[5] == "1", r[6] == "1"})
		}
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(order, func(t *Trip) bool {
		return len(t.times) < 2 || !slices.ContainsFunc(t.times, func(c Timing) bool { return c.stop.inCity })
	}), nil
}

func (net *Network) indexStations() {
	groups := map[string]int{}
	nearby := map[string][]int{}
	var counts []int
	for _, t := range net.trips {
		if !slices.IsSortedFunc(t.times, func(a, b Timing) int { return int(a.seq) - int(b.seq) }) {
			slices.SortFunc(t.times, func(a, b Timing) int { return int(a.seq) - int(b.seq) })
		}
		for _, c := range t.times {
			p := c.stop
			if p.station < 0 {
				id, ok := groups[p.group]
				// Bus platforms at a rail interchange can have their own DHID.
				if !ok {
					for _, candidate := range nearby[p.name] {
						total := net.stations[candidate].Point
						count := float64(counts[candidate])
						center := Point{total[0] / count, total[1] / count}
						if meters(center, p.pos) < 260 {
							id, ok = candidate, true
							groups[p.group] = id
							break
						}
					}
				}
				if !ok {
					id = len(net.stations)
					groups[p.group] = id
					nearby[p.name] = append(nearby[p.name], id)
					net.stations = append(net.stations, Station{Name: p.name})
					counts = append(counts, 0)
				}
				p.station = id
				counts[id]++
				for i := range 2 {
					net.stations[id].Point[i] += p.pos[i]
				}
			}
			s := &net.stations[p.station]
			if !slices.Contains(s.Modes, t.route.mode) {
				s.Modes = append(s.Modes, t.route.mode)
			}
		}
	}
	for i := range net.stations {
		for j := range 2 {
			net.stations[i].Point[j] /= float64(counts[i])
		}
	}
}

func sameStops(a, b []Timing) bool {
	return slices.EqualFunc(a, b, func(x, y Timing) bool { return x.stop == y.stop })
}

func (net *Network) linkPaths(shapes map[string][]Point) {
	examples := map[string][]*Trip{}
	for _, t := range net.trips {
		for _, prev := range examples[t.shape] {
			if sameStops(t.times, prev.times) {
				t.path = prev.path
				break
			}
		}
		if t.path != nil {
			continue
		}
		points := make([]Point, len(t.times))
		for i, c := range t.times {
			points[i] = c.stop.pos
		}
		path, indices := matchShape(shapes[t.shape], points)
		t.path = &Path{path, indices}
		examples[t.shape] = append(examples[t.shape], t)
	}
}

func loadNetwork(filename, stopPrefix string) (*Network, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	a := archive{}
	for _, file := range z.File {
		a[file.Name] = file
	}
	if a["trips.txt"] == nil {
		return nil, fmt.Errorf("kein GTFS-Fahrplan")
	}
	// Shapes and departures are independent streams in the ZIP archive.
	shapes := map[string][]Point{}
	done := make(chan error, 1)
	go func() {
		done <- a.read("shapes", "shape_id shape_pt_lat shape_pt_lon shape_pt_sequence", func(r []string) {
			p := point(r[1], r[2])
			points := shapes[r[0]]
			idx := number(r[3])
			if idx < 0 || idx > 100000 {
				return
			}
			if idx < len(points) {
				points[idx] = p
			} else {
				for len(points) < idx {
					points = append(points, p)
				}
				points = append(points, p)
			}
			shapes[r[0]] = points
		})
	}()
	trips, err := a.loadTimes(stopPrefix)
	shapeErr := <-done
	if err != nil {
		return nil, err
	}
	if shapeErr != nil {
		return nil, shapeErr
	}
	if len(trips) == 0 {
		return nil, fmt.Errorf("keine Fahrten im Stadtgebiet")
	}
	net := &Network{trips: trips, version: a["trips.txt"].Modified.Format("02.01.2006")}
	net.indexStations()
	net.linkPaths(shapes)
	return net, nil
}
