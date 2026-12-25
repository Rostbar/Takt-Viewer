package main

import "testing"

func TestMappedLegDirectionAndDetours(t *testing.T) {
	a, b := Point{48.1, 11.5}, Point{48.1, 11.51}
	bend := Point{48.101, 11.505}
	shape := []Point{a, bend, b}
	routes := []mappedRoute{{shape, makeLocalShape(shape)}}
	if got := mappedLeg(routes, a, b, 100); len(got) != 1 || got[0] != bend {
		t.Fatalf("missing bend: %v", got)
	}
	if got := mappedLeg(routes, b, a, 100); len(got) != 0 {
		t.Fatal("used the opposite direction")
	}
	if got := mappedLeg(routes, a, Point{48.104, 11.51}, 100); len(got) != 0 {
		t.Fatal("matched an off-route platform")
	}
	shape[1] = Point{48.12, 11.505}
	routes[0].localShape = makeLocalShape(shape)
	if got := mappedLeg(routes, a, b, 100); len(got) != 0 {
		t.Fatal("accepted a large detour")
	}
}

func TestMunichSubwayGeometry(t *testing.T) {
	// U6 from Sendlinger Tor to Marienplatz followed by an unmapped diversion.
	stops := []Timing{
		{stop: &Platform{pos: Point{48.13348, 11.56713}}},
		{stop: &Platform{pos: Point{48.13768, 11.57645}}},
		{stop: &Platform{pos: Point{48.14, 11.56}}},
	}
	a := &Trip{route: Route{mode: "u", line: "U6"}, times: stops}
	b := &Trip{route: a.route, times: stops}
	n := &Network{trips: []*Trip{a, b}}
	n.linkPaths(nil)
	linkMunichPaths(n)
	if a.path != b.path || a.path.indices[1] <= 1 || a.path.indices[2] != a.path.indices[1]+1 {
		t.Fatalf("unexpected path: %v", a.path)
	}
	for i, c := range stops {
		if a.path.points[a.path.indices[i]] != c.stop.pos {
			t.Fatalf("lost platform %d", i)
		}
	}
}

func TestDortmundGeometry(t *testing.T) {
	// VRR Stadtbahn and short H-Bahn workings use different names in OSM.
	trips := []*Trip{
		{route: Route{mode: "u", line: "U41"}, times: []Timing{
			{stop: &Platform{pos: Point{51.51828, 7.46026}}}, // Dortmund Hbf
			{stop: &Platform{pos: Point{51.51519, 7.4621}}},  // Kampstraße
		}},
		{route: Route{mode: "h", line: "HB5"}, times: []Timing{
			{stop: &Platform{pos: Point{51.48158, 7.40908}}}, // Eichlinghofen H-Bahn
			{stop: &Platform{pos: Point{51.48495, 7.41284}}}, // Campus Süd
		}},
	}
	n := &Network{trips: trips}
	n.linkPaths(nil)
	linkDortmundPaths(n)
	for _, trip := range trips {
		p := trip.path
		if len(p.points) <= 2 || p.indices[1] != len(p.points)-1 || p.points[0] != trip.times[0].stop.pos || p.points[len(p.points)-1] != trip.times[1].stop.pos {
			t.Fatalf("unmatched or misplaced %s: %v", trip.route.line, p)
		}
	}
}
