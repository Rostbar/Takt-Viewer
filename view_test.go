package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCombinedMap(t *testing.T) {
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	const date = "20270101"
	for _, key := range []string{"hamburg", "bremen"} {
		mode, name := "rail", "Bremen Hbf"
		if key == "bremen" {
			mode, name = "tram", "Bremen Hauptbahnhof"
		}
		a, b := &Platform{station: 0}, &Platform{station: 1}
		trip := &Trip{id: "same", route: Route{mode: mode, line: "1"}, service: &Service{exceptions: map[string]bool{date: true}},
			times: []Timing{{stop: a, dep: 10, arr: 10}, {stop: b, dep: 90, arr: 90}},
			path:  &Path{points: []Point{{53.08, 8.81}, {53.2, 8.8}}, indices: []int{0, 1}}}
		cities[key].network.Store(&Network{trips: []*Trip{trip}, stations: []Station{
			{Name: name, Point: Point{53.08, 8.81}, Modes: []string{mode}},
			{Name: key, Point: Point{53.2, 8.8}, Modes: []string{mode}},
		}})
	}
	v := cities.snapshot("all")
	if len(v.stations) != 3 || len(v.stations[0].Modes) != 2 || len(v.shared[0]) != 2 {
		t.Fatal("missing common interchange", v.stations)
	}
	for i, key := range []string{"hamburg", "bremen"} {
		ride := v.ride(key + "/" + date + "/same")
		if ride == nil || ride.Stops[0].Station != 0 || ride.Stops[1].Station != i+1 {
			t.Fatal("mixed up local ID", key, ride)
		}
	}
	if v.ride(date+"/same") != nil || v.ride("berlin/"+date+"/same") != nil {
		t.Fatal("ambiguous ID was accepted")
	}
	if len(cities["hamburg"].network.Load().stations[0].Modes) != 1 {
		t.Fatal("mutated timetable")
	}
	cities["berlin"].network.Store(&Network{stations: []Station{{Name: "Berlin Hbf"}}})
	req := httptest.NewRequest(http.MethodGet, "/api/departures?city=all&station=0", nil)
	q := req.URL.Query()
	q.Set("version", v.version)
	req.URL.RawQuery = q.Encode()
	rec := httptest.NewRecorder()
	cities.api(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatal("accepted a stop from an older snapshot")
	}
}
