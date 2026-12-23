package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

func TestCologneTimetable(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "vrs.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	files := map[string]string{
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"routes":         "route_id,route_short_name,route_type,route_long_name\na,18,0,\nb,S11,2,\nc,,2,RE1 (RRX)\nd,133,3,",
		"trips":          "trip_id,service_id,route_id,trip_headsign,shape_id\n1,s,a,Bonn,\n2,s,b,B,\n3,s,c,B,\n4,s,d,B,\n5,s,d,C,",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station
de:05315:10:2:1,Köln Hbf (Gleis 1),50.943,6.959,de:05315:10
de:05315:10,Köln Hbf,50.943,6.959,
y,B,51,7,
z,C,51.2,7,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
1,de:05315:10:2:1,1,08:00:00,08:00:00,,1
1,y,2,08:10:00,08:10:00,1,
2,de:05315:10:2:1,1,08:05:00,08:05:00,,1
2,y,2,08:10:00,08:10:00,1,
3,de:05315:10:2:1,1,08:10:00,08:10:00,,1
3,y,2,08:20:00,08:20:00,1,
4,de:05315:10:2:1,1,08:20:00,08:20:00,,1
4,y,2,08:30:00,08:30:00,1,
5,y,1,08:30:00,08:30:00,,1
5,z,2,08:40:00,08:40:00,1,`,
		"shapes": "shape_id,shape_pt_lat,shape_pt_lon,shape_pt_sequence",
	}
	for name, body := range files {
		w, err := z.Create(name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	n, err := loadNetwork(f.Name(), colognePrefix, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 4 || len(n.stations) != 2 || n.stations[0].Name != "Köln Hbf" || n.trips[2].route.line != "RE1" {
		t.Fatal("incorrect VRS coverage, interchange or route name", n.stations)
	}
	for i, mode := range []string{"tram", "s", "rail", "bus"} {
		if n.trips[i].route.mode != mode {
			t.Fatal("wrong VRS transport mode", n.trips[i].route)
		}
	}
	target := n.trips[0]
	source := &Trip{id: "national", route: Route{id: "kvb", line: "18", mode: "tram"}, service: target.service,
		times: []Timing{{stop: &Platform{id: "x", pos: n.stations[0].Point}, arr: 28800, dep: 28800}, {stop: &Platform{id: "y", pos: n.stations[1].Point}, arr: 29400, dep: 29400, seq: 1}}}
	u := &Update{trip: &gtfs.TripUpdate{Trip: &gtfs.TripDescriptor{TripId: proto.String("national")}, StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{{StopId: proto.String("y"), StopSequence: proto.Uint32(1), Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(120)}}}}}
	rt := &Realtime{Timestamp: time.Now().Unix(), Updates: map[string]*Update{"20261220/national": u}}
	index := map[string]*Trip{"national": source}
	matched := matchNational(index, n, rt, true).Updates["20261220/1"]
	if matched == nil || target.instance("20261220", 0, matched).Calls[1].Arr != 29520 {
		t.Fatal("lost KVB delay")
	}
	source.route.mode = "bus"
	if len(matchNational(index, n, rt, true).Updates) > 0 {
		t.Fatal("matched tram update to bus")
	}
}
