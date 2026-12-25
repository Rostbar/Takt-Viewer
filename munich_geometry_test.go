package main

import "testing"

func TestMunichLegDirectionAndDetours(t *testing.T) {
	a, b := Point{48.1, 11.5}, Point{48.1, 11.51}
	bend := Point{48.101, 11.505}
	shape := []Point{a, bend, b}
	routes := []munichRoute{{shape, makeLocalShape(shape)}}
	if got := munichLeg(routes, a, b, 100); len(got) != 1 || got[0] != bend {
		t.Fatalf("missing bend: %v", got)
	}
	if got := munichLeg(routes, b, a, 100); len(got) != 0 {
		t.Fatal("used the opposite direction")
	}
	if got := munichLeg(routes, a, Point{48.104, 11.51}, 100); len(got) != 0 {
		t.Fatal("matched an off-route platform")
	}
	shape[1] = Point{48.12, 11.505}
	routes[0].localShape = makeLocalShape(shape)
	if got := munichLeg(routes, a, b, 100); len(got) != 0 {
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
