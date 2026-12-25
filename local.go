package main

import (
	"log"
	"sync"
	"time"
)

// Municipal DHIDs select trips from the operators' timetables. GTFS.DE
// has different stop IDs. Preselect a wider area there and verify every
// stop, scheduled time and service date before applying an update.
const (
	colognePrefix  = "de:05315:"
	munichPrefix   = "de:09162:"
	dortmundPrefix = "de:05913:"
)

func cologneArea(point Point) bool {
	return point[0] >= 50.78 && point[0] <= 51.11 && point[1] >= 6.73 && point[1] <= 7.23
}

func localArea(point Point) bool {
	return cologneArea(point) || (point[0] >= 51.40 && point[0] <= 51.62 && point[1] >= 7.29 && point[1] <= 7.66) ||
		(point[0] >= 48.02 && point[0] <= 48.29 && point[1] >= 11.30 && point[1] <= 11.80)
}

// A single download and lookup table serve all three cities independently of
// the local schedules and rail forecasts, even on a slow connection.
type localSource struct {
	dir   string
	mu    sync.Mutex
	check time.Time
	trips map[string]*Trip
}

func (s *localSource) index() map[string]*Trip {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.check) {
		return s.trips
	}
	path, err := localTimetable(s.dir)
	if err == nil {
		var table *railTimetable
		table, err = readNational(path, localTransit)
		if err == nil {
			s.trips = table.trips
		}
	}
	if err != nil {
		log.Println("Köln, München und Dortmund, Zuordnung der Echtzeitdaten:", err)
		s.check = time.Now().Add(time.Hour)
	} else {
		s.check = time.Now().Add(24 * time.Hour)
	}
	return s.trips
}

func (c *City) pollLocal() {
	for {
		n := c.activeNetwork()
		if trips := c.local.index(); trips != nil {
			if rt := c.rail.latest(); fresh(rt) {
				matched := matchNational(trips, n, rt, true)
				if len(matched.Updates) == 0 {
					matched = nil
				}
				n.realtime.Store(matched)
			}
		}
		time.Sleep(25 * time.Second)
	}
}
