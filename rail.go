package main

import (
	"archive/zip"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

// Retain national rail trips for translating hvv updates and supplementing
// the VBN timetable, which omits several regional rail operators.
type RailIndex struct {
	trips    map[string]*Trip
	bremen   map[string]*Trip
	cityRail map[string]*Trip
	lower    map[string]*Trip
}

// Include trains serving the main hubs and shorter workings in the Bremen
// region. The nationwide regional rail feed has no VBN fare zone column.
func bremenRailStop(p *Platform) bool {
	if p.pos[0] < 52.75 || p.pos[0] > 53.65 || p.pos[1] < 7.95 || p.pos[1] > 9.5 {
		return false
	}
	if strings.HasPrefix(p.name, "Bremen") || strings.HasPrefix(p.name, "Bremerhaven") {
		return true
	}
	switch p.name {
	case "Oldenburg(Oldb) Hbf", "Oldenburg(Oldb)Hbf", "Bad Zwischenahn",
		"Verden(Aller)", "Rotenburg(Wümme)", "Delmenhorst", "Osterholz-Scharmbeck",
		"Syke", "Twistringen", "Hude", "Hude(Oldb)", "Nordenham", "Wildeshausen":
		return true
	}
	return false
}

type railTimetable struct {
	trips             map[string]*Trip
	hamburg           map[string]bool
	version, revision string
}

type nationalFeed int

const (
	regional nationalFeed = iota
	longDistance
	localTransit
)

// The GTFS.DE archives omit headsigns and shapes. They carry the trip and
// stop IDs needed to translate real-time updates to a local timetable.
func readNational(path string, kind nationalFeed) (*railTimetable, error) {
	ice := kind == longDistance
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	a := archive{}
	for _, file := range z.File {
		a[file.Name] = file
	}
	services, err := a.services()
	if err != nil {
		return nil, err
	}

	routes := map[string]Route{}
	columns := "route_id route_short_name"
	if kind == localTransit {
		columns += " route_type"
	}
	err = a.read("routes", columns, func(r []string) {
		if ice {
			line := strings.Join(strings.Fields(r[1]), " ")
			if line == "ICE" || strings.HasPrefix(line, "ICE ") {
				routes[r[0]] = Route{id: r[0], line: line, mode: "ice"}
			}
		} else if r[1] != "" {
			line := strings.ReplaceAll(r[1], " ", "")
			mode := "rail"
			if kind == localTransit {
				mode = "bus"
				switch r[2] {
				case "0":
					mode = "tram"
					// DSW21's light rail lines U43 and U44 also have
					// tram records in the national timetable.
					if line == "U43" || line == "U44" {
						mode = "u"
					}
				case "4":
					mode = "ferry"
				case "7":
					mode = "h"
				case "1":
					mode = "u"
				}
			} else if strings.HasPrefix(line, "RS") {
				mode = "s"
			}
			routes[r[0]] = Route{id: r[0], line: line, mode: mode}
		}
	})
	if err != nil {
		return nil, err
	}
	stops := map[string]*Platform{}
	hamburg := map[string]bool{}
	err = a.read("stops", "stop_id stop_lat stop_lon stop_name parent_station", func(r []string) {
		group := r[4]
		if group == "" {
			group = r[0]
		}
		p := &Platform{id: r[0], pos: point(r[1], r[2]), name: r[3], group: group, station: -1}
		p.inCity = localArea(p.pos) || (kind == localTransit && hamburgArea(p.pos)) || (kind == regional && (bremenRailStop(p) || inLowerSaxony(p.pos)))
		stops[r[0]] = p
		if kind == regional && !inLowerSaxony(p.pos) && hamburgArea(p.pos) {
			hamburg[r[0]] = true
		}
	})
	if err != nil {
		return nil, err
	}

	if ice {
		for _, p := range stops {
			// Use interchange names, not platform numbers. Most non-local
			// parent names add tariff-zone prefixes, so keep the rail name there.
			if p.id == p.group {
				continue
			}
			if parent := stops[p.group]; parent != nil {
				if strings.Contains(parent.name, "(Berlin)") || strings.HasPrefix(parent.name, "S+U Berlin ") || strings.HasPrefix(parent.name, "Hamburg, ") || cologneArea(parent.pos) && strings.Contains(parent.name, "Köln") {
					p.name = strings.TrimPrefix(parent.name, "Hamburg, ")
				}
			}
			name, _, _ := strings.Cut(p.name, " Gl.")
			p.name = cleanName(name)
		}
	}

	// Count every stop (including those outside the area), so the mobile
	// index can allocate each selected trip's timing slice only once.
	type tripSize struct {
		count int
		keep  bool
	}
	sizes := map[string]tripSize{}
	err = a.read("stop_times", "trip_id stop_id", func(r []string) {
		size := sizes[r[0]]
		size.count++
		if p := stops[r[1]]; p != nil && (ice || p.inCity || hamburg[r[1]]) {
			size.keep = true
		}
		sizes[r[0]] = size
	})
	if err != nil {
		return nil, err
	}
	local := map[string]*Trip{}
	err = a.read("trips", "trip_id route_id service_id", func(r []string) {
		size := sizes[r[0]]
		if !size.keep {
			return
		}
		route, ok := routes[r[1]]
		if service := services[r[2]]; service != nil && ok {
			local[r[0]] = &Trip{id: r[0], route: route, service: service, times: make([]Timing, 0, size.count)}
		}
	})
	if err != nil {
		return nil, err
	}
	sizes = nil
	err = a.read("stop_times", "trip_id stop_id stop_sequence arrival_time departure_time pickup_type drop_off_type", func(r []string) {
		trip := local[r[0]]
		if trip == nil {
			return
		}
		stop := stops[r[1]]
		arr, dep := seconds(r[3]), seconds(r[4])
		if stop == nil || arr < 0 || dep < 0 {
			delete(local, r[0])
			return
		}
		trip.times = append(trip.times, Timing{stop: stop, seq: uint16(number(r[2])), arr: arr, dep: dep, noBoard: r[5] == "1", noAlight: r[6] == "1"})
	})
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(local, func(_ string, t *Trip) bool { return t == nil || len(t.times) < 2 })
	if len(local) == 0 {
		return nil, fmt.Errorf("keine passenden Bahnfahrten im Fahrplan")
	}
	for _, t := range local {
		slices.SortFunc(t.times, func(a, b Timing) int { return int(a.seq) - int(b.seq) })
		t.head = t.times[len(t.times)-1].stop.name
	}
	modified := a["trips.txt"].Modified
	// The compressed archive often has unset modification timestamps.
	if a["feed_info.txt"] != nil {
		_ = a.read("feed_info", "feed_version", func(row []string) {
			version := row[0]
			if len(version) >= 8 {
				if day, err := time.Parse("20060102", version[len(version)-8:]); err == nil {
					modified = day
				}
			}
		})
	}
	version := "–"
	if modified.Year() >= 2000 {
		version = modified.Format("02.01.2006")
	}
	return &railTimetable{trips: local, hamburg: hamburg, version: version,
		revision: fmt.Sprintf("%x-%x-%x", a["trips.txt"].CRC32, a["stop_times.txt"].CRC32, a["stops.txt"].CRC32)}, nil
}

func loadRail(path string) (*RailIndex, error) {
	table, err := readNational(path, regional)
	if err != nil {
		return nil, err
	}
	local, hamburg := table.trips, table.hamburg
	bremen := map[string]*Trip{}
	cityRail := map[string]*Trip{}
	lower := map[string]*Trip{}
	for id, t := range local {
		if slices.ContainsFunc(t.times, func(c Timing) bool { return localArea(c.stop.pos) }) {
			cityRail[id] = t
		}
		// RE4/RB41 services reaching Hamburg already have shapes in hvv.
		if slices.ContainsFunc(t.times, func(c Timing) bool { return hamburg[c.stop.id] }) {
			continue
		}
		delete(local, id)
		if slices.ContainsFunc(t.times, func(c Timing) bool { return bremenRailStop(c.stop) }) {
			bremen[id] = t
		} else if slices.ContainsFunc(t.times, func(c Timing) bool { return inLowerSaxony(c.stop.pos) }) {
			lower[id] = t
		}
	}
	return &RailIndex{trips: local, bremen: bremen, cityRail: cityRail, lower: lower}, nil
}

// Keep GTFS.DE IDs separate from VBN IDs. Network indexing mutates platform
// and path data, so do not give it the shared reference timetable.
func (index *RailIndex) bremenTrips() []*Trip {
	return copyRegionalTrips(index.bremen)
}

func copyRegionalTrips(source map[string]*Trip) []*Trip {
	platforms := map[*Platform]*Platform{}
	trips := make([]*Trip, 0, len(source))
	for _, id := range slices.Sorted(maps.Keys(source)) {
		t := *source[id]
		t.id = "rv:" + id
		t.shape = "rv:" + t.route.id
		t.times = slices.Clone(t.times)
		for i, c := range t.times {
			if platforms[c.stop] == nil {
				p := *c.stop
				p.id = "rv:" + p.id
				p.group = "rv:" + p.group
				if p.name == "Bremen Hbf" {
					p.name = "Bremen Hauptbahnhof"
				}
				platforms[c.stop] = &p
			}
			t.times[i].stop = platforms[c.stop]
		}
		t.head = t.times[len(t.times)-1].stop.name
		trips = append(trips, &t)
	}
	return trips
}

func (index *RailIndex) bremenUpdates(rt *Realtime) map[string]*Update {
	return regionalUpdates(index.bremen, rt)
}

func regionalUpdates(source map[string]*Trip, rt *Realtime) map[string]*Update {
	updates := map[string]*Update{}
	for key, u := range rt.Updates {
		date, id, _ := strings.Cut(key, "/")
		t := source[id]
		if t == nil || !u.Matches(t.route.id) {
			continue
		}
		day, err := time.Parse("20060102", date)
		if err != nil || !t.service.active(date, day.Weekday()) {
			continue
		}
		// Validate the national trip, including its original stop sequence,
		// before prefixing IDs on the independent copy.
		if translated := railUpdate(u, t, t); translated != nil {
			translated.trip.Trip.TripId = proto.String("rv:" + id)
			for _, st := range translated.trip.StopTimeUpdate {
				st.StopId = proto.String("rv:" + st.GetStopId())
			}
			updates[date+"/rv:"+id] = translated
		}
	}
	return updates
}

// GTFS.DE reports whole minutes while local schedules can use seconds. Require both
// times and coordinates to agree at every stop, in the same order.
func railStopsMatch(source, target []Timing) bool {
	return slices.EqualFunc(source, target, func(a, b Timing) bool {
		arr, dep := a.arr-b.arr, a.dep-b.dep
		return arr >= -60 && arr <= 60 && dep >= -60 && dep <= 60 && meters(a.stop.pos, b.stop.pos) <= 250
	})
}

func isLocalMode(mode string) bool {
	return mode == "tram" || mode == "bus" || mode == "u" || mode == "h" || mode == "ferry"
}

func railTarget(source *Trip, candidates []*Trip, date string, weekday time.Weekday) *Trip {
	var target *Trip
	for _, t := range candidates {
		if isLocalMode(source.route.mode) && t.route.mode != source.route.mode {
			continue
		}
		if !t.service.active(date, weekday) || !railStopsMatch(source.times, t.times) {
			continue
		}
		if target != nil {
			return nil
		}
		target = t
	}
	return target
}

// Check the realtime IDs against the national timetable before translating.
// A feed update may straddle a change of static timetable.
func railUpdate(u *Update, source, target *Trip) *Update {
	trip := proto.Clone(u.trip).(*gtfs.TripUpdate)
	trip.Trip.TripId = proto.String(target.id)
	trip.Trip.RouteId = proto.String(target.route.id)
	first := 0
	for _, st := range trip.StopTimeUpdate {
		i := first
		for ; i < len(source.times); i++ {
			call := source.times[i]
			if st.StopSequence != nil && uint32(call.seq) != st.GetStopSequence() {
				continue
			}
			if st.GetStopId() != "" && call.stop.id != st.GetStopId() {
				continue
			}
			break
		}
		if i == len(source.times) {
			return nil
		}
		if st.StopSequence == nil {
			// Loops require a sequence number to distinguish repeated stops.
			if st.GetStopId() == "" || slices.ContainsFunc(source.times[i+1:], func(call Timing) bool { return call.stop.id == st.GetStopId() }) {
				return nil
			}
		}
		first = i + 1
		st.StopSequence = proto.Uint32(uint32(target.times[i].seq))
		st.StopId = proto.String(target.times[i].stop.id)
	}
	return &Update{Cancelled: u.Cancelled, trip: trip}
}

func (index *RailIndex) match(net *Network, rt *Realtime) *Realtime {
	return matchNational(index.trips, net, rt, false)
}

func matchNational(trips map[string]*Trip, net *Network, rt *Realtime, local bool) *Realtime {
	result := &Realtime{Timestamp: rt.Timestamp, Updates: map[string]*Update{}}
	byLine := map[string][]*Trip{}
	for _, t := range net.trips {
		isLocal := isLocalMode(t.route.mode)
		isTrain := t.route.mode == "rail" || t.route.mode == "s"
		if (local && isLocal || !local && isTrain) && !strings.HasPrefix(t.id, "rv:") {
			line := strings.ReplaceAll(t.route.line, " ", "")
			byLine[line] = append(byLine[line], t)
		}
	}
	for key, u := range rt.Updates {
		date, id, _ := strings.Cut(key, "/")
		source := trips[id]
		if source == nil || !u.Matches(source.route.id) {
			continue
		}
		day, err := time.Parse("20060102", date)
		if err != nil || !source.service.active(date, day.Weekday()) {
			continue
		}
		target := railTarget(source, byLine[source.route.line], date, day.Weekday())
		if target == nil {
			continue
		}
		outKey := date + "/" + target.id
		if _, exists := result.Updates[outKey]; exists {
			// Multiple source trips matched the same local trip. Reject all.
			result.Updates[outKey] = nil
			continue
		}
		if update := railUpdate(u, source, target); update != nil {
			result.Updates[outKey] = update
		}
	}
	maps.DeleteFunc(result.Updates, func(_ string, u *Update) bool { return u == nil })
	return result
}
