package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// All stop numbers and vehicle IDs in a response belong to one consistent
// snapshot. Two operators can assign the very same ID to different trips.
type regionView struct {
	key, prefix string
	stations    []int
	net         *Network
	feed        *Realtime
}

type feedStatus struct {
	Version string
	Updated int64
}

type mapView struct {
	regions      []regionView
	through      throughServices
	hamburgBuses map[string][]*Service
	shared       map[int][]string
	stations     []Station
	feeds        map[string]feedStatus
	version      string
	updated      int64
}

func (cities Cities) snapshot(key string) *mapView {
	keys := []string{key}
	if key == "all" {
		keys = []string{"berlin", "hamburg", "bremen", "niedersachsen", "koeln", "muenchen", "dortmund", "ice"}
	}
	view := &mapView{feeds: make(map[string]feedStatus), shared: map[int][]string{}}
	byName := map[string][]int{}
	var connect *Network
	for _, id := range keys {
		city := cities[id]
		if city == nil {
			continue
		}
		city.lastRequest.Store(time.Now().Unix())
		city.start.Do(func() { go city.run() })
		n := city.network.Load()
		if id == "bremen" {
			connect = n
		}
		if id == "niedersachsen" {
			if key == "all" {
				n = connect
			}
			if n != nil {
				n = n.lowerSaxony
			}
		}
		if n == nil {
			continue
		}
		feed := n.currentFeed()
		region := regionView{key: id, net: n, feed: feed}
		if key == "all" {
			region.prefix = id + "/"
			view.version += fmt.Sprintf("%s:%s:%s:%d|", id, n.version, n.revision, len(n.stations))
		} else {
			view.version = n.version
		}
		region.stations = make([]int, len(n.stations))
		for i, s := range n.stations {
			s.Region = id
			region.stations[i] = view.addStation(s, byName)
		}
		if id == "hamburg" {
			view.hamburgBuses = n.hamburgBuses
		}
		if id == "koeln" {
			view.through = n.through
		}
		view.regions = append(view.regions, region)
		view.feeds[id] = feedStatus{n.version, feed.Timestamp}
		view.updated = max(view.updated, feed.Timestamp)
	}
	return view
}

// Operators publish their own stop IDs. Join co-located interchanges
// across feeds without ever changing the original network's station list.
func (v *mapView) addStation(s Station, byName map[string][]int) int {
	name := strings.ReplaceAll(s.Name, " Hauptbahnhof", " Hbf")
	for _, id := range byName[name] {
		other := &v.stations[id]
		if other.Region == s.Region || meters(other.Point, s.Point) > 260 {
			continue
		}
		if !slices.Contains(v.shared[id], s.Region) {
			if v.shared[id] == nil {
				v.shared[id] = []string{other.Region}
			}
			v.shared[id] = append(v.shared[id], s.Region)
		}
		// A co-located stop from another network also has scheduled services.
		if other.Taxi != nil || s.Taxi != nil {
			taxi := other.Taxi
			if taxi == nil {
				taxi = s.Taxi
			}
			other.Taxi = &TaxiService{Lines: taxi.Lines}
		}
		other.Modes = slices.Clone(other.Modes)
		for _, mode := range s.Modes {
			if !slices.Contains(other.Modes, mode) {
				other.Modes = append(other.Modes, mode)
			}
		}
		if (s.Region == "niedersachsen" && inLowerSaxony(s.Point)) ||
			(s.Region == "bremen" && strings.HasPrefix(s.Name, "Bremen ")) ||
			(s.Region == "dortmund" && strings.HasPrefix(s.Name, "Dortmund ")) {
			other.Name, other.Region, other.Point = s.Name, s.Region, s.Point
		}
		return id
	}
	id := len(v.stations)
	byName[name] = append(byName[name], id)
	v.stations = append(v.stations, s)
	return id
}

func (region regionView) identify(r *Ride) {
	r.ID = region.prefix + r.ID
	for i := range r.Calls {
		r.Calls[i].Station = region.stations[r.Calls[i].Station]
	}
}

// Local queries can skip loading unrelated sets of departures. When planning
// across boundaries the walking graph joins nearby stops from both networks.
func (v *mapView) window(from, to int, stops ...int) []*Ride {
	var result []*Ride
	for _, region := range v.regions {
		if len(stops) > 0 && !slices.ContainsFunc(stops, func(i int) bool {
			return v.stations[i].Region == region.key || slices.Contains(v.shared[i], region.key)
		}) {
			continue
		}
		rides := region.net.window(region.feed, from, to)
		if region.key == "niedersachsen" && len(v.hamburgBuses) > 0 {
			rides = slices.DeleteFunc(rides, func(r *Ride) bool {
				date, _, _ := strings.Cut(r.ID, "/")
				return v.coveredInHamburg(r.Trip, date)
			})
		}
		if region.key == "dortmund" && len(v.through) > 0 {
			rides = slices.DeleteFunc(rides, func(r *Ride) bool {
				date, _, _ := strings.Cut(r.ID, "/")
				return v.through.covers(r.Trip, date)
			})
		}
		for _, ride := range rides {
			region.identify(ride)
		}
		result = append(result, rides...)
	}
	return result
}

func (v *mapView) ride(key string) *Journey {
	for _, region := range v.regions {
		local, ok := strings.CutPrefix(key, region.prefix)
		if !ok {
			continue
		}
		date, id, ok := strings.Cut(local, "/")
		day, err := time.ParseInLocation("20060102", date, berlin)
		if !ok || err != nil {
			return nil
		}
		for _, t := range region.net.trips {
			if t.id != id || !t.service.active(date, day.Weekday()) {
				continue
			}
			if region.key == "niedersachsen" && v.coveredInHamburg(t, date) {
				return nil
			}
			if region.key == "dortmund" && v.through.covers(t, date) {
				return nil
			}
			u := region.feed.Updates[local]
			if !u.Matches(t.route.id) {
				u = nil
			}
			if u != nil && u.Cancelled {
				return nil
			}
			r := t.instance(date, serviceStart(day), u)
			region.identify(r)
			first, last := limits(r.Calls)
			if first >= last {
				return nil
			}
			j := r.section(first, last)
			return &j
		}
	}
	return nil
}
