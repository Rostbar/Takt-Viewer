package main

import (
	"slices"
	"strings"
	"testing"
)

func TestMunichTimetable(t *testing.T) {
	// MVV's BOM precedes the opening quote. Both S-Bahn and tram use type 0.
	path := writeTimetable(t, map[string]string{
		"feed_info":      "feed_version\n20261222",
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"routes":         "\ufeff\"route_id\",route_short_name,route_type\na,S8,0\nb,19,0\nc,U5,1\nd,100,3\ne,RE 1,2",
		"trips":          "trip_id,service_id,route_id,trip_headsign,shape_id\n1,s,a,Airport,\n2,s,b,East,\n3,s,c,East,\n4,s,d,East,\n5,s,e,East,\n6,s,d,Outside,",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station
de:09162:100,München Hbf,48.140,11.558,
de:09162:100:1,Gleis 1,48.140,11.558,de:09162:100
de:09162:6,Hauptbahnhof (U Tram),48.141,11.561,
de:09162:6:2,Gleis 2,48.141,11.561,de:09162:6
de:09162:5,Ostbahnhof,48.127,11.604,
de:09162:5:3,Gleis 3,48.127,11.604,de:09162:5
x,Airport,48.354,11.786,
y,Outside,48.355,11.787,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
1,de:09162:100:1,1,08:00:00,08:00:00,,1
1,x,2,08:40:00,08:40:00,1,
2,de:09162:6:2,1,08:00:00,08:00:00,,1
2,de:09162:5:3,2,08:20:00,08:20:00,1,
3,de:09162:6:2,1,08:00:00,08:00:00,,1
3,de:09162:5:3,2,08:10:00,08:10:00,1,
4,de:09162:6:2,1,08:00:00,08:00:00,,1
4,de:09162:5:3,2,08:30:00,08:30:00,1,
5,de:09162:100:1,1,08:00:00,08:00:00,,1
5,de:09162:5:3,2,08:08:00,08:08:00,1,
6,x,1,08:00:00,08:00:00,,1
6,y,2,08:10:00,08:10:00,1,`,
		"shapes": "shape_id,shape_pt_lat,shape_pt_lon,shape_pt_sequence",
	})
	n, err := loadNetwork(path, munichPrefix, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 5 || len(n.stations) != 3 || !strings.HasSuffix(n.version, " · Version 20261222") {
		t.Fatal("wrong MVV coverage or credit", n.version, len(n.trips), n.stations)
	}
	for i, want := range []string{"s", "tram", "u", "bus", "rail"} {
		if n.trips[i].route.mode != want || n.trips[i].times[0].stop.station != 0 {
			t.Fatalf("wrong mode or disconnected central station for %s", want)
		}
	}
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	cities["muenchen"].network.Store(n)
	cities["ice"].network.Store(&Network{stations: []Station{
		{Name: "München Hbf", Point: Point{48.140, 11.558}, Modes: []string{"ice"}},
		{Name: "München Ost", Point: Point{48.127, 11.604}, Modes: []string{"ice"}},
	}})
	v := cities.snapshot("all")
	if len(v.stations) != 3 || !slices.Contains(v.stations[0].Modes, "ice") || v.stations[1].Name != "Airport" {
		t.Fatal("missing through service or ICE interchange", v.stations)
	}
}
