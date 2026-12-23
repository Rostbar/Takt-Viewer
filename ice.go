package main

import (
	"maps"
	"slices"
	"strings"
	"time"
)

func loadICE(path string) (*Network, error) {
	table, err := readNational(path, longDistance)
	if err != nil {
		return nil, err
	}
	trips := table.trips
	n := &Network{ice: trips, version: table.version, revision: table.revision}
	for _, id := range slices.Sorted(maps.Keys(trips)) {
		n.trips = append(n.trips, trips[id])
	}
	n.indexStations()
	n.linkICE()
	return n, nil
}

// The national feed also contains buses and regional trains. Validate route,
// service date and ordered calls against this specific timetable release.
func (n *Network) iceUpdates(rt *Realtime) *Realtime {
	updates := map[string]*Update{}
	for key, u := range rt.Updates {
		date, id, _ := strings.Cut(key, "/")
		t := n.ice[id]
		if t == nil || !u.Matches(t.route.id) {
			continue
		}
		d, err := time.Parse("20060102", date)
		if err != nil || !t.service.active(date, d.Weekday()) {
			continue
		}
		if matched := railUpdate(u, t, t); matched != nil {
			updates[key] = matched
		}
	}
	if len(updates) == 0 {
		return nil
	}
	return &Realtime{Timestamp: rt.Timestamp, Updates: updates}
}
