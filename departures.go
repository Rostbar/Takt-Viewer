package main

import (
	"slices"
	"time"
)

func (v *mapView) departureBoard(station, now int, iceOnly, later bool) []Departure {
	end := now + 2*3600
	rides := v.window(now, end, station)
	// Apply the ICE view before truncating a busy hub's departure board.
	if iceOnly {
		rides = slices.DeleteFunc(rides, func(r *Ride) bool { return r.Mode != "ice" })
	}
	board := departures(rides, station, now, end, 40)
	if !later || len(board) != 0 {
		return board
	}

	// Search one local calendar day at a time. GTFS trips after 24:00
	// count towards the date their passengers actually board.
	local := v.boardingTrips(station, iceOnly)
	until := int(time.Unix(int64(now), 0).In(berlin).AddDate(0, 0, 7).Unix())
	for from := end + 1; from <= until; from = end + 1 {
		day := time.Unix(int64(from), 0).In(berlin)
		next := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, berlin)
		end = min(until, int(next.Unix())-1)
		board = departures(local.window(from, end), station, from, end, 6)
		if len(board) != 0 {
			break
		}
	}
	return board
}

// Select possible boardings once, keeping the snapshot's original feed,
// station mapping and cross-network suppression rules. Only instantiate
// trips serving the stop when looking ahead through a gap in service.
func (v *mapView) boardingTrips(station int, iceOnly bool) *mapView {
	local := *v
	local.regions = nil
	for _, region := range v.regions {
		if !slices.Contains(region.stations, station) {
			continue
		}
		var trips []*Trip
		for _, t := range region.net.trips {
			if iceOnly && t.route.mode != "ice" {
				continue
			}
			for i, c := range t.times {
				if !c.noBoard && i+1 < len(t.times) && region.stations[c.stop.station] == station {
					trips = append(trips, t)
					break
				}
			}
		}
		if len(trips) != 0 {
			region.net = &Network{trips: trips}
			local.regions = append(local.regions, region)
		}
	}
	return &local
}
