package main

import (
	"strings"
	"time"
)

// VRR supplies platform labels even where there is no parent station.
// Keep the original platform IDs for real-time matching.
func cleanVRRStop(p *Platform) {
	p.name, _, _ = strings.Cut(p.name, " Gleis ")
	p.name, _, _ = strings.Cut(p.name, " Steig ")
	p.name = strings.TrimSuffix(p.name, " Gleis")
	p.name = strings.Join(strings.Fields(p.name), " ")
	if p.inCity && (strings.HasPrefix(p.name, "DO-") || strings.HasPrefix(p.name, "DO ")) {
		p.name = "Dortmund " + p.name[3:]
	}
}

// VRS and VRR publish the same through trains with different trip IDs
// and sometimes different construction schedules. Use VRS for a line and
// direction on days it covers. Keep short workings and standalone VRR.
type throughLine struct {
	line      string
	toCologne bool
}

type throughServices map[throughLine][]*Service

func cologneDortmundLine(t *Trip) (throughLine, bool) {
	if t.route.mode != "rail" && t.route.mode != "s" {
		return throughLine{}, false
	}
	cologne, dortmund := -1, -1
	for i, c := range t.times {
		if strings.HasPrefix(c.stop.id, colognePrefix) {
			cologne = i
		}
		if strings.HasPrefix(c.stop.id, dortmundPrefix) {
			dortmund = i
		}
	}
	return throughLine{t.route.line, cologne > dortmund}, cologne >= 0 && dortmund >= 0
}

func indexThroughServices(trips []*Trip) throughServices {
	lines := throughServices{}
	for _, t := range trips {
		if key, ok := cologneDortmundLine(t); ok {
			lines[key] = append(lines[key], t.service)
		}
	}
	return lines
}

func (lines throughServices) covers(t *Trip, date string) bool {
	if len(lines) == 0 {
		return false
	}
	key, ok := cologneDortmundLine(t)
	if !ok {
		return false
	}
	day, err := time.Parse("20060102", date)
	if err != nil {
		return false
	}
	for _, service := range lines[key] {
		if service.active(date, day.Weekday()) {
			return true
		}
	}
	return false
}
