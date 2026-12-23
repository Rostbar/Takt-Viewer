package main

import (
	"log"
	"path/filepath"
	"time"
)

// This DHID municipality code selects the actual city in the VRS timetable.
// The national index has no DHIDs. Preselect a wider box there, then require
// a matching local journey with the same stops, service date and times.
const colognePrefix = "de:05315:"

func cologneArea(point Point) bool {
	return point[0] >= 50.78 && point[0] <= 51.11 && point[1] >= 6.73 && point[1] <= 7.23
}

// Keep the larger national bus/tram index independent from the VRS map
// and regional predictions. A slow or offline download must not block them.
func (c *City) pollCologne() {
	var trips map[string]*Trip
	var check time.Time
	for {
		n := c.activeNetwork()
		if time.Now().After(check) {
			path, err := cologneTimetable(filepath.Dir(c.schedule.path))
			if err == nil {
				var table *railTimetable
				table, err = readNational(path, localVRS)
				if err == nil {
					trips = table.trips
				}
			}
			if err != nil {
				log.Println("Köln, Zuordnung der Echtzeitdaten:", err)
				check = time.Now().Add(time.Hour)
			} else {
				check = time.Now().Add(24 * time.Hour)
			}
		}
		if trips != nil {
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
