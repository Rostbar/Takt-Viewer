package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"log"
	"math"
	"strings"
)

// Independent route data © OpenStreetMap contributors (ODbL 1.0).
// See tracks/city_routes.py for the export query and simplification.
//
//go:embed tracks/munich.json.gz
var munichRoutes []byte

//go:embed tracks/dortmund.json.gz
var dortmundRoutes []byte

//go:embed tracks/niedersachsen.json.gz
var lowerSaxonyRoutes []byte

//go:embed tracks/beverstedt.json.gz
var beverstedtRoutes []byte

func readCityRoutes(routes []byte) (map[string][][]Point, error) {
	r, err := gzip.NewReader(bytes.NewReader(routes))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var data struct{ Lines map[string][][]Point }
	err = json.NewDecoder(r).Decode(&data)
	return data.Lines, err
}

type mappedRoute struct {
	points []Point
	localShape
}

// Match one hop at a time. This allows partial and diverted services to use
// their mapped sections even when the complete trip is absent from OSM.
func mappedLeg(routes []mappedRoute, from, to Point, radius float64) []Point {
	limit := 1.9*meters(from, to) + 250
	best := math.Inf(1)
	var points []Point
	for _, r := range routes {
		a, b := r.project(from), r.project(to)
		start := shapeCandidate{}
		startCost := math.Inf(1)
		for i := 1; i < len(r.points); i++ {
			// Minimize the length on this directed route plus a penalty for the
			// distance from each platform. A running minimum handles loops.
			x := r.candidate(a, 2*i-1)
			if x.errorSq <= radius*radius {
				if cost := 4*math.Sqrt(x.errorSq) - x.distance; cost < startCost {
					startCost, start = cost, x
				}
			}
			if math.IsInf(startCost, 1) {
				continue
			}
			y := r.candidate(b, 2*i-1)
			if y.errorSq > radius*radius || y.position <= start.position || y.distance <= start.distance || y.distance-start.distance > limit {
				continue
			}
			if cost := startCost + y.distance + 4*math.Sqrt(y.errorSq); cost < best {
				best = cost
				points = r.points[int(start.position)+1 : int(math.Ceil(y.position))]
			}
		}
	}
	return points
}

func linkMunichPaths(n *Network) {
	linkCityPaths(n, "München", munichRoutes)
}

func linkDortmundPaths(n *Network) {
	linkCityPaths(n, "Dortmund", dortmundRoutes)
}

func linkLowerSaxonyPaths(n *Network) {
	linkCityPaths(n, "Niedersachsen", lowerSaxonyRoutes)
}

func linkBeverstedtPaths(n *Network) {
	linkCityPaths(n, "Beverstedt", beverstedtRoutes)
}

func linkCityPaths(n *Network, city string, routes []byte) {
	data, err := readCityRoutes(routes)
	if err != nil {
		log.Printf("%s, Strecken: %v", city, err)
		return
	}
	modes := map[string]string{"rail": "train", "s": "train", "u": "subway", "tram": "tram", "bus": "bus", "h": "monorail"}
	lines := map[string][]*Trip{}
	for _, t := range n.trips {
		ref := strings.ReplaceAll(t.route.line, " ", "")
		key := modes[t.route.mode] + "/" + strings.TrimSuffix(ref, "(RRX)")
		// HB5 and HB7 are short workings along the Dortmund HB1 guideway.
		if (key == "monorail/HB5" || key == "monorail/HB7") && len(data[key]) == 0 {
			key = "monorail/HB1"
		}
		// Preserve richer geometry if a future release provides shapes.
		if len(data[key]) > 0 && len(t.path.points) == len(t.times) {
			lines[key] = append(lines[key], t)
		}
	}
	for key, trips := range lines {
		var routes []mappedRoute
		for _, points := range data[key] {
			routes = append(routes, mappedRoute{points, makeLocalShape(points)})
		}
		radius := 100.0
		switch trips[0].route.mode {
		case "u", "s", "rail":
			radius = 220
		}
		// Cache by platform, not station, to preserve opposite directions.
		legs := map[[2]*Platform][]Point{}
		var patterns []*Trip
		for _, t := range trips {
			var path *Path
			for _, prev := range patterns {
				if sameStops(t.times, prev.times) {
					path = prev.path
					break
				}
			}
			if path == nil {
				patterns = append(patterns, t)
				path = &Path{}
				for i, c := range t.times {
					if i > 0 {
						pair := [2]*Platform{t.times[i-1].stop, c.stop}
						points, ok := legs[pair]
						if !ok {
							points = mappedLeg(routes, pair[0].pos, pair[1].pos, radius)
							legs[pair] = points
						}
						path.points = append(path.points, points...)
					}
					path.indices = append(path.indices, len(path.points))
					path.points = append(path.points, c.stop.pos)
				}
			}
			t.path = path
		}
	}
}
