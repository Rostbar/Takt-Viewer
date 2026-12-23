package main

import (
	"bytes"
	"compress/gzip"
	"container/heap"
	_ "embed"
	"encoding/json"
	"log"
	"math"
	"slices"
	"strconv"
)

// Independent track data © OpenStreetMap contributors (ODbL 1.0).
// See tracks/prepare.py for the export query and simplification.
//
//go:embed tracks/ice.json.gz
var iceTracks []byte

type trackSegment struct {
	Lines  []string
	Points []Point
}

type railEdge struct {
	to     int
	length float64
	lines  []string
}

type railGraph struct {
	points   []Point
	edges    [][]railEdge
	stations [][]int
}

func readTracks() ([]trackSegment, error) {
	r, err := gzip.NewReader(bytes.NewReader(iceTracks))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var data struct{ Segments []trackSegment }
	err = json.NewDecoder(r).Decode(&data)
	return data.Segments, err
}

func buildGraph(segments []trackSegment, stations []Station) *railGraph {
	g := &railGraph{stations: make([][]int, len(stations))}
	ids := map[Point]int{}
	for _, s := range segments {
		prev := -1
		for _, p := range s.Points {
			id, exists := ids[p]
			if !exists {
				id = len(g.points)
				ids[p] = id
				g.points = append(g.points, p)
				g.edges = append(g.edges, nil)
			}
			if prev >= 0 && id != prev {
				d := meters(g.points[prev], p)
				g.edges[prev] = append(g.edges[prev], railEdge{id, d, s.Lines})
				g.edges[id] = append(g.edges[id], railEdge{prev, d, s.Lines})
			}
			prev = id
		}
	}
	// A station can be served by several parallel or non-connected tracks.
	// Consider nearby candidates independently for each end of a leg.
	for i, s := range stations {
		for id, p := range g.points {
			if math.Abs(p[0]-s.Point[0]) < 0.005 && math.Abs(p[1]-s.Point[1]) < 0.009 && meters(p, s.Point) < 500 {
				g.stations[i] = append(g.stations[i], id)
			}
		}
	}
	return g
}

type railStep struct {
	id   int
	cost float64
}
type railQueue []railStep

func (q railQueue) Len() int           { return len(q) }
func (q railQueue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q railQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *railQueue) Push(x any)        { *q = append(*q, x.(railStep)) }
func (q *railQueue) Pop() any {
	a := *q
	item := a[len(a)-1]
	*q = a[:len(a)-1]
	return item
}

// Find a plausible rail path between consecutive calls. Prefer tracks tagged
// for this line. Never draw a major detour to compensate for missing tracks.
func (g *railGraph) between(line string, from, to int, stations []Station) []Point {
	if from == to || len(g.stations[from]) == 0 || len(g.stations[to]) == 0 {
		return nil
	}
	a, b := stations[from].Point, stations[to].Point
	maxLength := meters(a, b)*1.6 + 2000
	queue := railQueue{}
	best := map[int]railStep{}
	for _, id := range g.stations[from] {
		cost := meters(a, g.points[id]) * 2
		best[id] = railStep{-1, cost}
		heap.Push(&queue, railStep{id, cost})
	}
	end := -1
	limit := maxLength * 1.5
	for len(queue) > 0 {
		step := heap.Pop(&queue).(railStep)
		if step.cost >= limit {
			break
		}
		if step.cost > best[step.id].cost {
			continue
		}
		if slices.Contains(g.stations[to], step.id) {
			if cost := step.cost + meters(b, g.points[step.id])*2; cost < limit {
				end, limit = step.id, cost
			}
		}
		for _, e := range g.edges[step.id] {
			weight := 1.0
			if !slices.Contains(e.lines, line) {
				weight = 1.5
			}
			cost := step.cost + weight*e.length
			if old, ok := best[e.to]; ok && old.cost <= cost {
				continue
			}
			best[e.to] = railStep{step.id, cost}
			heap.Push(&queue, railStep{e.to, cost})
		}
	}
	var path []Point
	length := 0.0
	prev := b
	for id := end; id >= 0; id = best[id].id {
		p := g.points[id]
		length += meters(prev, p)
		path = append(path, p)
		prev = p
	}
	if length+meters(prev, a) > maxLength {
		return nil
	}
	slices.Reverse(path)
	return path
}

func (n *Network) linkICE() {
	segments, err := readTracks()
	if err != nil {
		log.Print("ICE-Strecken: ", err)
		n.linkPaths(nil)
		return
	}
	g := buildGraph(segments, n.stations)
	type leg struct {
		line     string
		from, to int
	}
	legs := map[leg][]Point{}
	paths := map[string]*Path{}
	for _, t := range n.trips {
		// Many service calendars share one pattern. Store its geometry once.
		key := []byte(t.route.line)
		for _, c := range t.times {
			key = strconv.AppendInt(append(key, '/'), int64(c.stop.station), 10)
		}
		if path := paths[string(key)]; path != nil {
			t.path = path
			continue
		}
		path := &Path{}
		for i, c := range t.times {
			to := c.stop.station
			if i > 0 {
				from := t.times[i-1].stop.station
				k := leg{t.route.line, from, to}
				points, found := legs[k]
				if !found {
					points = g.between(k.line, from, to, n.stations)
					legs[k] = points
					back := slices.Clone(points)
					slices.Reverse(back)
					legs[leg{k.line, to, from}] = back
				}
				path.points = append(path.points, points...)
			}
			path.indices = append(path.indices, len(path.points))
			path.points = append(path.points, n.stations[to].Point)
		}
		paths[string(key)] = path
		t.path = path
	}
}
