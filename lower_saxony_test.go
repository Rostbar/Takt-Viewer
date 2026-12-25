package main

import (
	"testing"
	"time"
)

func TestStateAndBremen(t *testing.T) {
	// Both networks share a physical platform but not station indices.
	path := writeTimetable(t, map[string]string{
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"routes":         "route_id,route_short_name,route_type\na,8,1\nb,100,3",
		"trips":          "trip_id,service_id,route_id,trip_headsign,shape_id\n1,s,a,Hannover,\n2,s,b,Bremen,\n3,s,b,Outside,",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station,zone_id
h,Hannover Hbf,52.376,9.742,,
k,Hannover Kröpcke,52.373,9.738,,
b,Bremen Hbf,53.083,8.81,,VBN-VBN
x,Other,51,13,,
y,Outside,51,14,,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
1,k,1,08:00:00,08:00:00,,1
1,h,2,08:10:00,08:10:00,1,
2,h,1,08:30:00,08:30:00,,1
2,b,2,09:30:00,09:30:00,1,
3,x,1,08:20:00,08:20:00,,1
3,y,2,08:40:00,08:40:00,1,`,
		"shapes": "shape_id,shape_pt_lat,shape_pt_lon,shape_pt_sequence",
	})
	n, err := loadNetwork(path, "VBN", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 1 || n.lowerSaxony == nil || len(n.lowerSaxony.trips) != 1 || n.trips[0].id != "2" || n.lowerSaxony.trips[0].id != "1" {
		t.Fatal("wrong Connect service areas")
	}
	if n.trips[0].times[0].stop.station != 0 || n.lowerSaxony.trips[0].times[1].stop.station != 1 {
		t.Fatal("cross-network platform indices")
	}
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	cities["bremen"].network.Store(n)
	cities["hamburg"].network.Store(&Network{stations: []Station{{Name: "Hannover Hbf", Point: Point{52.376, 9.742}, Modes: []string{"rail"}}}})
	v := cities.snapshot("all")
	if len(v.stations) != 3 || v.stations[0].Region != "niedersachsen" || v.stations[0].Name != "Hannover Hauptbahnhof" || len(v.stations[0].Modes) != 3 {
		t.Fatal("broken Hannover interchange", v.stations)
	}
	if len(cities.snapshot("niedersachsen").stations) != 2 || v.ride("niedersachsen/20261228/1") == nil || v.ride("bremen/20261228/1") != nil {
		t.Fatal("unexpected region IDs")
	}
	day, _ := time.ParseInLocation("20060102", "20261228", berlin)
	start := serviceStart(day) + 8*3600
	if len(v.window(start, start+3600, 0)) != 2 {
		t.Fatal("duplicated or missing departures")
	}
}

func TestStateSupplement(t *testing.T) {
	n := &Network{trips: []*Trip{{route: Route{mode: "s", line: "S 1"}}}}
	st := &Platform{name: "Hannover Hbf", station: -1}
	idx := &RailIndex{lower: map[string]*Trip{
		"existing": {route: Route{line: "S1"}},
		"extra":    {id: "extra", route: Route{line: "RE2", mode: "rail"}, times: []Timing{{stop: st}, {stop: st}}},
	}}
	n.supplementRail(idx)
	if len(n.trips) != 2 || n.trips[1].id != "rv:extra" || n.trips[1].head != "Hannover Hauptbahnhof" || st.name != "Hannover Hbf" {
		t.Fatal("incorrect national supplement or mutation of shared timetable")
	}
}

func TestStateCrossBorderBus(t *testing.T) {
	t1 := &Trip{route: Route{line: "149", mode: "bus"}, service: &Service{exceptions: map[string]bool{"20261228": true}}}
	v := &mapView{hamburgBuses: indexHamburgBuses([]*Trip{t1})}
	bus := &Trip{route: t1.route, times: []Timing{
		{stop: &Platform{name: "Winsen(Luhe) Bahnhof", pos: Point{53.36, 10.2}}},
		{stop: &Platform{name: "Hamburg Bf. Harburg", pos: Point{53.456, 9.99}}},
	}}
	if !v.coveredInHamburg(bus, "20261228") || v.coveredInHamburg(bus, "20261229") {
		t.Fatal("wrong service day for overlapping trips")
	}
	bus.route.line = "2844"
	if v.coveredInHamburg(bus, "20261228") {
		t.Fatal("lost Connect-only line")
	}
	bus.route.line = "149"
	bus.times = bus.times[:1]
	if v.coveredInHamburg(bus, "20261228") {
		t.Fatal("lost short working inside the state")
	}
}
