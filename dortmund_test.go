package main

import (
	"strings"
	"testing"
	"time"
)

func TestVRRCatalog(t *testing.T) {
	const catalog = `{"result":{"resources":[
  {"url":"https://other.example/unsafe.zip","format":"ZIP","created":"2026-12-24"},
  {"url":"https://api.opendata-oepnv.de/new.zip","format":"ZIP","created":"2026-12-03"},
  {"url":"https://www.opendata-oepnv.de/old.zip","format":"ZIP","created":"2026-10-15"}
 ]}}`
	if got, err := vrrURL(strings.NewReader(catalog)); err != nil || got != "https://api.opendata-oepnv.de/new.zip" {
		t.Fatalf("unexpected VRR URL %q, %v", got, err)
	}
	if _, err := vrrURL(strings.NewReader("{}")); err == nil {
		t.Fatal("empty catalog accepted")
	}
}

func TestDortmundTimetable(t *testing.T) {
	path := writeTimetable(t, map[string]string{
		"feed_info":      "feed_version\n20261201",
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"routes":         "route_id,route_short_name,route_type\na,U43,1\nb,HB2,405\nc,RE1 (RRX),106\nd,AST,3",
		"trips":          "trip_id,service_id,route_id,trip_headsign,shape_id\n1,s,a,,\n2,s,b,,\n3,s,c,,\n4,s,d,,",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station
de:05913:1:1:01,DO-Stadion Gleis 1,51.49,7.46,
de:05913:1:1:02,Dortmund Stadion Gleis 2,51.49,7.46,
de:05913:131_Parent,Dortmund Hbf,51.517,7.46,
de:05913:131:1:01,Dortmund Hbf Steig 1,51.517,7.46,de:05913:131_Parent
de:05315:11201,Köln Hbf,50.94,6.96,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
1,de:05913:131:1:01,1,08:00:00,08:00:00,,1
1,de:05913:1:1:01,2,08:10:00,08:10:00,1,
2,de:05913:1:1:02,1,08:00:00,08:00:00,,1
2,de:05913:131:1:01,2,08:10:00,08:10:00,1,
3,de:05913:131:1:01,1,08:00:00,08:00:00,,1
3,de:05315:11201,2,09:30:00,09:30:00,1,
4,de:05913:1:1:01,1,08:20:00,08:20:00,,1
4,de:05913:131:1:01,2,08:40:00,08:40:00,1,`,
		"shapes": "shape_id,shape_pt_lat,shape_pt_lon,shape_pt_sequence",
	})
	n, err := loadNetwork(path, dortmundPrefix, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 3 || len(n.stations) != 3 || n.trips[0].head != "Dortmund Stadion" || n.trips[1].head != "Dortmund Hbf" || n.trips[0].route.mode != "u" || n.trips[1].route.mode != "h" || n.trips[2].route.line != "RE1" {
		t.Fatal("incorrect VRR modes, destination or platform grouping", n.stations, len(n.trips))
	}
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	cities["dortmund"].network.Store(n)
	const day = "20261228"
	const id = "dortmund/" + day + "/3"
	if cities.snapshot("all").ride(id) == nil {
		t.Fatal("lost VRR through train before Cologne loaded")
	}
	copyTrain := *n.trips[2]
	copyTrain.service = &Service{exceptions: map[string]bool{day: true}}
	cities["koeln"].network.Store(&Network{stations: n.stations, trips: []*Trip{&copyTrain}, through: indexThroughServices([]*Trip{&copyTrain})})
	all := cities.snapshot("all")
	if all.stations[0].Region != "dortmund" || all.ride(id) != nil || all.ride("koeln/"+day+"/3") == nil || all.ride("dortmund/20261229/3") == nil || cities.snapshot("dortmund").ride(day+"/3") == nil {
		t.Fatal("incorrect handling of the Cologne/Dortmund overlap")
	}
	date, _ := time.ParseInLocation("20060102", day, berlin)
	start := serviceStart(date) + 8*3600
	if got := len(all.window(start, start+3600)); got != 3 {
		t.Fatalf("got %d rides instead of three", got)
	}
	short := copyTrain
	short.times = short.times[:1]
	if all.through.covers(&short, day) {
		t.Fatal("short working suppressed")
	}
}
