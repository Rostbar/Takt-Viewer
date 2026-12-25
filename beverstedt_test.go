package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestBeverstedtLocalService(t *testing.T) {
	stops := []Timing{
		{stop: &Platform{name: "Beverstedt Wachholz", pos: Point{53.440327, 8.811983}, inBremen: true}},
		{stop: &Platform{name: "Beverstedt Rathaus", pos: Point{53.43508, 8.819065}, inBremen: true}},
		{stop: &Platform{name: "Beverstedt Logestraße/Aldi", pos: Point{53.433235, 8.822932}, inBremen: true}},
	}
	regular := &Trip{route: Route{mode: "bus", line: "575"}, times: stops}
	taxi := &Trip{route: Route{mode: "bus", line: "41"}, times: append(stops, Timing{stop: &Platform{name: "Beverstedt Wehldorf", station: 1}})}
	other := &Trip{route: taxi.route, times: []Timing{{stop: &Platform{name: "Bremen Hauptbahnhof", inBremen: true}}}}
	trips, state := splitConnect([]*Trip{taxi, regular, other})
	network := &Network{trips: trips, stations: make([]Station, 2)}
	network.separateBeverstedtTaxis()
	trips = network.trips
	a, b := network.stations[0].Taxi, network.stations[1].Taxi
	if a == nil || b == nil || a.Only || !b.Only || len(a.Lines) != 1 || a.Lines[0] != "41" {
		t.Fatal("missing taxi information", a, b)
	}
	if len(state) != 0 || len(trips) != 2 || trips[0] != regular || trips[1] != other {
		t.Fatal("wrong regional services", trips, state)
	}
	n := &Network{trips: []*Trip{regular}}
	n.linkPaths(nil)
	linkBeverstedtPaths(n)
	if regular.path.indices[1] <= 1 || regular.path.indices[2] <= regular.path.indices[1]+1 {
		t.Fatal("missing bends", regular.path)
	}
	for i, s := range stops {
		if regular.path.points[regular.path.indices[i]] != s.stop.pos {
			t.Fatal("moved platform", i)
		}
	}
	original := regular.path
	linkBeverstedtPaths(n)
	if regular.path != original {
		t.Fatal("replaced existing route geometry")
	}
}

func TestBeverstedtStationLocation(t *testing.T) {
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	n := &Network{stations: []Station{{Name: "Beverstedt Rathaus", Point: Point{53.43515, 8.81894}}, {Name: "Bremen Hauptbahnhof", Point: Point{53.0831, 8.8139}}}}
	cities["bremen"].network.Store(n)
	rec := httptest.NewRecorder()
	cities.api(rec, httptest.NewRequest("GET", "/api/stations?city=all", nil))
	var response struct{ Stations []Station }
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Stations) != 2 || !response.Stations[0].InLowerSaxony || response.Stations[0].Region != "bremen" || response.Stations[1].InLowerSaxony || n.stations[0].InLowerSaxony {
		t.Fatal(response.Stations)
	}
}
