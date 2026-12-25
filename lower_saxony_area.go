package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
)

// State boundary © OpenStreetMap contributors (ODbL 1.0).
// The export query and checks are in tracks/lower_saxony.py.
//
//go:embed tracks/lower_saxony.json.gz
var lowerSaxonyBoundary []byte

type boundaryEdge struct{ a, b Point }

// Index short latitude bands once, instead of testing every edge of the
// state boundary at each stop in the national and local timetables.
func latitudeBand(lat float64) int { return int(lat * 500) }

var lowerSaxonyBands = func() map[int][]boundaryEdge {
	r, err := gzip.NewReader(bytes.NewReader(lowerSaxonyBoundary))
	if err != nil {
		panic(err)
	}
	defer r.Close()
	var data struct{ Ways [][]Point }
	if err := json.NewDecoder(r).Decode(&data); err != nil {
		panic(err)
	}
	bands := map[int][]boundaryEdge{}
	for _, way := range data.Ways {
		for i := 1; i < len(way); i++ {
			a, b := way[i-1], way[i]
			if a[0] == b[0] {
				continue
			}
			if a[0] > b[0] {
				a, b = b, a
			}
			for k := latitudeBand(a[0]); k <= latitudeBand(b[0]); k++ {
				bands[k] = append(bands[k], boundaryEdge{a, b})
			}
		}
	}
	return bands
}()

func inLowerSaxony(p Point) bool {
	// Count crossings of an eastbound ray. Half-open intervals avoid
	// counting vertices twice. Inner rings toggle Bremen back out.
	inside := false
	for _, edge := range lowerSaxonyBands[latitudeBand(p[0])] {
		a, b := edge.a, edge.b
		if p[0] >= a[0] && p[0] < b[0] && p[1] < a[1]+(p[0]-a[0])*(b[1]-a[1])/(b[0]-a[0]) {
			inside = !inside
		}
	}
	return inside
}
