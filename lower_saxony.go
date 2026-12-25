package main

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Connect and the national rail feed use several names for the same hubs.
// Keep the platform coordinates and IDs for prediction matching.
func lowerSaxonyName(name string) string {
	name = strings.Replace(name, ", Hauptbahnhof", " Hauptbahnhof", 1)
	switch name {
	case "Hannover Hbf", "Braunschweig Hbf", "Wolfsburg Hbf", "Hildesheim Hbf", "Emden Hbf":
		return strings.TrimSuffix(name, " Hbf") + " Hauptbahnhof"
	case "Oldenburg(Oldb) Hbf":
		return "Oldenburg(Oldb)Hbf"
	}
	return name
}

// KVG lists these Beverstedt routes as advance-booking shared taxis.
// Connect encodes them as buses with ordinary pickup rules. A line number
// alone is ambiguous, including within VBN, so also check the served stops.
// https://kvg-bus.de/cuxhaven/mobilitaet/anruf-sammel-taxi-ast/
func beverstedtAST(t *Trip) bool {
	if t.route.mode != "bus" {
		return false
	}
	switch t.route.line {
	case "41", "42", "43", "44", "45", "46", "47", "48", "59":
		return slices.ContainsFunc(t.times, func(c Timing) bool {
			return strings.HasPrefix(c.stop.name, "Beverstedt ")
		})
	}
	return false
}

type TaxiService struct {
	Lines []string
	Only  bool
}

// Index the stops first so even taxi-only stops still appear on the map.
// Keep the booking information, but never invent unconfirmed vehicle trips.
func (n *Network) separateBeverstedtTaxis() {
	regular := make([]bool, len(n.stations))
	n.trips = slices.DeleteFunc(n.trips, func(t *Trip) bool {
		taxi := beverstedtAST(t)
		for _, c := range t.times {
			id := c.stop.station
			if !taxi {
				regular[id] = true
				continue
			}
			s := &n.stations[id]
			if s.Taxi == nil {
				s.Taxi = &TaxiService{}
			}
			if !slices.Contains(s.Taxi.Lines, t.route.line) {
				s.Taxi.Lines = append(s.Taxi.Lines, t.route.line)
			}
		}
		return taxi
	})
	for id, s := range n.stations {
		if s.Taxi != nil {
			slices.Sort(s.Taxi.Lines)
			s.Taxi.Only = !regular[id]
		}
	}
}

// A Connect trip belongs to exactly one network. Keep all stops of trips
// entering the original Bremen tariff area there. Each index assigns its
// own station numbers, so copy the platforms used by the second region.
func splitConnect(trips []*Trip) (bremen, state []*Trip) {
	platforms := map[*Platform]*Platform{}
	for _, t := range trips {
		if slices.ContainsFunc(t.times, func(c Timing) bool { return c.stop.inBremen }) {
			bremen = append(bremen, t)
			continue
		}
		for i, c := range t.times {
			if platforms[c.stop] == nil {
				p := *c.stop
				platforms[c.stop] = &p
			}
			t.times[i].stop = platforms[c.stop]
		}
		state = append(state, t)
	}
	return
}

// Connect includes local S-Bahn and several regional operators. Keep their
// shapes. Add missing lines with independent, namespaced national trip IDs.
func (n *Network) supplementRail(index *RailIndex) {
	lines := map[string]bool{}
	for _, t := range n.trips {
		if t.route.mode == "rail" || t.route.mode == "s" {
			lines[strings.ReplaceAll(t.route.line, " ", "")] = true
		}
	}
	n.supplemental = map[string]*Trip{}
	for id, t := range index.lower {
		if !lines[t.route.line] {
			n.supplemental[id] = t
		}
	}
	trains := copyRegionalTrips(n.supplemental)
	for _, t := range trains {
		if strings.HasPrefix(t.route.line, "S") && number(strings.TrimPrefix(t.route.line, "S")) > 0 {
			t.route.mode = "s"
		}
		for _, c := range t.times {
			c.stop.name = lowerSaxonyName(c.stop.name)
		}
		t.head = t.times[len(t.times)-1].stop.name
	}
	n.trips = append(n.trips, trains...)
}

func (n *Network) lowerRailUpdates(index *RailIndex, rt *Realtime) *Realtime {
	result := matchNational(index.lower, n, rt, false)
	maps.Copy(result.Updates, regionalUpdates(n.supplemental, rt))
	if len(result.Updates) == 0 {
		return nil
	}
	return result
}

// hvv publishes the buses reaching Hamburg, while Connect also includes
// shorter workings that never enter the city and lines missing from hvv.
func indexHamburgBuses(trips []*Trip) map[string][]*Service {
	lines := map[string][]*Service{}
	for _, t := range trips {
		if t.route.mode == "bus" {
			lines[t.route.line] = append(lines[t.route.line], t.service)
		}
	}
	return lines
}

func (v *mapView) coveredInHamburg(t *Trip, date string) bool {
	if t.route.mode != "bus" || len(v.hamburgBuses[t.route.line]) == 0 {
		return false
	}
	if !slices.ContainsFunc(t.times, func(c Timing) bool {
		p := c.stop
		return p.pos[0] >= 53.35 && p.pos[0] <= 53.76 && p.pos[1] >= 9.65 && p.pos[1] <= 10.40 && (strings.HasPrefix(p.name, "Hamburg ") || strings.HasPrefix(p.name, "Hamburg-"))
	}) {
		return false
	}
	day, err := time.Parse("20060102", date)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(v.hamburgBuses[t.route.line], func(s *Service) bool { return s.active(date, day.Weekday()) })
}
