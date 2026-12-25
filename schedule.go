package main

import (
	"archive/zip"
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

type Point [2]float64

type Station struct {
	Name          string
	Region        string
	Point         Point
	Modes         []string
	InLowerSaxony bool         `json:"InLowerSaxony,omitempty"`
	Taxi          *TaxiService `json:"Taxi,omitempty"`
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
	inBremen        bool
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
	realtime     atomic.Pointer[Realtime]
	regional     atomic.Pointer[Realtime]
	rail         *RailIndex
	through      throughServices
	lowerSaxony  *Network
	supplemental map[string]*Trip
	hamburgBuses map[string][]*Service
	ice          map[string]*Trip
	stations     []Station
	trips        []*Trip
	version      string
	revision     string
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
	// MVV puts a UTF-8 BOM before some quoted column names.
	input := bufio.NewReader(stream)
	if prefix, _ := input.Peek(3); string(prefix) == "\uFEFF" {
		input.Discard(3)
	}
	reader := csv.NewReader(input)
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
	if name == "Bremen Hbf" {
		return "Bremen Hauptbahnhof"
	}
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

// A feed can cover a whole state. Count stops before allocating timetables
// so we only retain trips reaching the area, including their outer stops.
// The rows of a trip need not be contiguous or in travel order.
func (a archive) countStops(stops map[string]*Platform) (map[string]int, error) {
	type count struct {
		size  int
		local bool
	}
	all := make(map[string]*count)
	var lastID string
	var last *count
	err := a.read("stop_times", "trip_id stop_id", func(r []string) {
		if last == nil || lastID != r[0] {
			lastID, last = r[0], all[r[0]]
			if last == nil {
				last = &count{}
				all[strings.Clone(lastID)] = last
			}
		}
		last.size++
		if !last.local {
			if p := stops[r[1]]; p != nil {
				last.local = p.inCity
			}
		}
	})
	if err != nil {
		return nil, err
	}
	local := make(map[string]int)
	for id, c := range all {
		if c.local && c.size >= 2 {
			local[id] = c.size
		}
	}
	return local, nil
}

func (a archive) loadTrips(counts map[string]int, stopPrefix string) (map[string]*Trip, error) {
	services, err := a.services()
	if err != nil {
		return nil, err
	}
	modes := map[string]string{
		"3": "bus", "700": "bus", "0": "tram", "900": "tram", "1": "u", "400": "u",
		"109": "s", "2": "rail", "100": "rail", "106": "rail",
		"402": "u", "702": "bus", "1200": "ferry", "4": "ferry", "715": "bus",
	}
	vrs := stopPrefix == colognePrefix
	if stopPrefix == dortmundPrefix {
		modes["405"] = "h"
	}
	routes := map[string]Route{}
	columns := "route_id route_short_name route_type"
	if vrs {
		columns += " route_long_name"
	}
	err = a.read("routes", columns, func(r []string) {
		if mode := modes[r[2]]; mode != "" {
			line := r[1]
			if vrs {
				if line == "" {
					line = strings.TrimSuffix(r[3], " (RRX)")
				}
				if mode == "rail" && strings.HasPrefix(line, "S") {
					mode = "s"
				}
			}
			if stopPrefix == dortmundPrefix {
				line = strings.TrimSuffix(line, " (RRX)")
				// AST services need a booking. They are not scheduled buses.
				if line == "AST" {
					return
				}
			}
			// MVV labels the S-Bahn as type 0, the same as a tram.
			if stopPrefix == munichPrefix && (mode == "tram" || mode == "rail") && len(line) > 1 && line[0] == 'S' && number(strings.TrimSpace(line[1:])) > 0 {
				mode = "s"
			}
			routes[r[0]] = Route{r[0], line, mode}
		}
	})
	if err != nil {
		return nil, err
	}
	// csv.Reader returns fields backed by an entire row. Keep only the
	// identifiers we need and share the many repeated destinations/shapes.
	pool := make(map[string]string)
	intern := func(value string) string {
		if existing, ok := pool[value]; ok {
			return existing
		}
		value = strings.Clone(value)
		pool[value] = value
		return value
	}
	trips := make(map[string]*Trip, len(counts))
	err = a.read("trips", "trip_id service_id route_id trip_headsign shape_id", func(r []string) {
		count := counts[r[0]]
		if count == 0 {
			return
		}
		service := services[r[1]]
		route, ok := routes[r[2]]
		if service != nil && ok {
			id := strings.Clone(r[0])
			trips[id] = &Trip{
				id: id, head: intern(cleanName(r[3])), shape: intern(r[4]),
				route: route, service: service, times: make([]Timing, 0, count),
			}
		}
	})
	return trips, err
}

func (a archive) loadTimes(stopPrefix string) ([]*Trip, error) {
	stops := make(map[string]*Platform)
	columns := "stop_id stop_name stop_lat stop_lon parent_station"
	if stopPrefix == "VBN" {
		columns += " zone_id"
	}
	err := a.read("stops", columns, func(r []string) {
		group := r[4]
		if group == "" {
			parts := strings.SplitN(r[0], ":", 4)
			group = strings.Join(parts[:min(3, len(parts))], ":")
			if stopPrefix != dortmundPrefix || len(parts) < 3 {
				group += "|" + r[1]
			}
		}
		pos := point(r[2], r[3])
		local := strings.HasPrefix(r[0], stopPrefix)
		inBremen := false
		name := cleanName(r[1])
		if stopPrefix == "VBN" {
			// VBN tariff tokens also occur on isolated, distant stops in the statewide file.
			inBremen = pos[0] >= 52.3 && pos[0] <= 53.82 && pos[1] >= 7.55 && pos[1] <= 9.85 && slices.Contains(strings.Split(r[5], "|"), "VBN-VBN")
			local = inBremen || inLowerSaxony(pos)
			if !inBremen {
				name = lowerSaxonyName(name)
			}
		}
		stops[r[0]] = &Platform{id: r[0], group: group, name: name, pos: pos, station: -1, inCity: local, inBremen: inBremen}
	})
	if err != nil {
		return nil, err
	}
	// VRS, VRR and MVV include platform numbers in stop names. Use the station's
	// canonical name for search, favorites and the interchange with ICE.
	if stopPrefix == colognePrefix || stopPrefix == munichPrefix || stopPrefix == dortmundPrefix {
		for _, p := range stops {
			if parent := stops[p.group]; parent != nil {
				p.name = parent.name
			}
			if stopPrefix == dortmundPrefix {
				cleanVRRStop(p)
			}
			if stopPrefix == munichPrefix {
				// MVV separates the underground and surface platforms
				// from the rail platforms at the central interchange.
				switch p.group {
				case "de:09162:6", "de:09162:100":
					p.group, p.name = "de:09162:100", "München Hbf"
				case "de:09162:5":
					p.name = "München Ost"
				case "de:09162:10":
					p.name = "München-Pasing"
				}
			}
		}
	}
	counts, err := a.countStops(stops)
	if err != nil {
		return nil, err
	}
	trips, err := a.loadTrips(counts, stopPrefix)
	if err != nil {
		return nil, err
	}
	order := make([]*Trip, 0, len(trips))
	var lastID string
	var last *Trip
	err = a.read("stop_times", "trip_id stop_id stop_sequence arrival_time departure_time pickup_type drop_off_type", func(r []string) {
		if lastID != r[0] {
			lastID, last = r[0], trips[r[0]]
		}
		if last == nil {
			return
		}
		p := stops[r[1]]
		if p == nil {
			return
		}
		arr, dep := seconds(r[3]), seconds(r[4])
		if arr < 0 {
			arr = dep
		}
		if dep < 0 {
			dep = arr
		}
		if arr >= 0 {
			if len(last.times) == 0 {
				order = append(order, last)
			}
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
		if t.shape == "" {
			// Trips without route geometry use the ordered stops directly.
			points := make([]Point, len(t.times))
			indices := make([]int, len(t.times))
			for i, c := range t.times {
				points[i], indices[i] = c.stop.pos, i
			}
			t.path = &Path{points, indices}
			continue
		}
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

func loadNetwork(filename, stopPrefix string, rail *RailIndex) (*Network, error) {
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
	trips, err := a.loadTimes(stopPrefix)
	if err != nil {
		return nil, err
	}
	if len(trips) == 0 {
		return nil, fmt.Errorf("keine Fahrten im Stadtgebiet")
	}
	var stateTrips []*Trip
	if stopPrefix == "VBN" {
		trips, stateTrips = splitConnect(trips)
	}
	if rail != nil {
		trains := rail.bremenTrips()
		lines := map[string]bool{}
		for _, t := range trains {
			lines[strings.ReplaceAll(t.route.line, " ", "")] = true
		}
		trips = slices.DeleteFunc(trips, func(t *Trip) bool {
			return (t.route.mode == "rail" || t.route.mode == "s") && lines[strings.ReplaceAll(t.route.line, " ", "")]
		})
		trips = append(trips, trains...)
	}
	modified := a["trips.txt"].Modified
	// Some repackaged archives omit ZIP timestamps. Use the date of the
	// cached download instead of the ZIP epoch in that case.
	includeRetrieval := stopPrefix == munichPrefix || stopPrefix == dortmundPrefix
	if modified.Year() < 2000 || includeRetrieval {
		if info, err := os.Stat(filename); err == nil {
			modified = info.ModTime().In(berlin)
		}
	}
	net := &Network{trips: trips, rail: rail, version: modified.Format("02.01.2006"),
		revision: fmt.Sprintf("%x-%x", a["stop_times.txt"].CRC32, a["stops.txt"].CRC32)}
	if includeRetrieval && a["feed_info.txt"] != nil {
		// Include the download date and publisher version in the credits.
		err := a.read("feed_info", "feed_version", func(row []string) {
			if row[0] != "" {
				net.version += " · Version " + row[0]
			}
		})
		if err != nil {
			return nil, err
		}
	}
	if stopPrefix == "VBN" {
		state := &Network{trips: stateTrips, version: net.version, revision: net.revision}
		if rail != nil {
			state.supplementRail(rail)
		}
		state.indexStations()
		net.lowerSaxony = state
	}
	net.indexStations()
	if stopPrefix == "de:02000:" {
		net.hamburgBuses = indexHamburgBuses(trips)
	}
	if stopPrefix == colognePrefix {
		net.through = indexThroughServices(trips)
	}
	if stopPrefix == dortmundPrefix {
		for _, t := range trips {
			if strings.TrimSpace(t.head) == "" {
				t.head = t.times[len(t.times)-1].stop.name
			}
		}
	}
	// Load only the shapes referenced by local trips. Waiting until after
	// stop indexing avoids keeping the raw geometry and CSV lookup tables
	// in memory at the same time.
	shapes := map[string][]Point{}
	if net.lowerSaxony != nil {
		net.separateBeverstedtTaxis()
		trips = append(slices.Clip(net.trips), net.lowerSaxony.trips...)
	}
	for _, t := range trips {
		if t.shape != "" {
			shapes[t.shape] = nil
		}
	}
	err = a.read("shapes", "shape_id shape_pt_lat shape_pt_lon shape_pt_sequence", func(r []string) {
		points, needed := shapes[r[0]]
		if !needed {
			return
		}
		idx := number(r[3])
		if idx < 0 || idx > 100000 {
			return
		}
		p := point(r[1], r[2])
		if idx < len(points) {
			points[idx] = p
		} else {
			for len(points) <= idx {
				points = append(points, p)
			}
			shapes[r[0]] = points
		}
	})
	if err != nil {
		return nil, err
	}
	net.linkPaths(shapes)
	if net.lowerSaxony != nil {
		// Beverstedt's local buses are in the VBN part of Connect.
		linkBeverstedtPaths(net)
		net.lowerSaxony.linkPaths(shapes)
		linkLowerSaxonyPaths(net.lowerSaxony)
	}
	if stopPrefix == munichPrefix {
		linkMunichPaths(net)
	} else if stopPrefix == dortmundPrefix {
		linkDortmundPaths(net)
	}
	return net, nil
}
