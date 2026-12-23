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

func TestICEFeed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fv.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	files := map[string]string{
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"feed_info":      "feed_version\nlatest-free-20261219",
		"routes":         "route_id,route_short_name\na,ICE 18\nb,IC 77\nc,ICE\nd,ICEBUS",
		"trips":          "trip_id,service_id,route_id\n1,s,a\n2,s,b\n3,s,c\n4,s,d",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station
x,Berlin Hbf (tief) Gl. 2,52.525,13.369,x0
y,Hamburg Hbf,53.552,10.007,y0
x0,S+U Berlin Hauptbahnhof,52.525,13.369,
y0,"Hamburg, Hamburg Hbf",53.552,10.007,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
1,y,1,25:10:00,25:10:00,1,
2,x,0,23:00:00,23:00:00,,1
1,x,0,23:00:00,23:00:00,,1
2,y,1,25:10:00,25:10:00,1,
3,x,0,23:30:00,23:30:00,,1
3,y,1,25:40:00,25:40:00,1,
4,x,0,23:00:00,23:00:00,,1
4,y,1,25:10:00,25:10:00,1,`,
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
	n, err := loadICE(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 2 || n.ice["1"] == nil || n.ice["3"] == nil || n.version != "19.12.2026" {
		t.Fatal("incorrect long-distance services or release date")
	}
	trip := n.ice["1"]
	if trip.route.mode != "ice" || trip.route.line != "ICE 18" || trip.head != "Hamburg Hbf" || trip.times[0].stop.name != "S+U Berlin Hauptbahnhof" {
		t.Fatal("incorrect ICE interchange or destination")
	}
	if trip.path.indices[1] < 20 || trip.path.points[trip.path.indices[1]] != n.stations[trip.times[1].stop.station].Point {
		t.Fatal("Berlin to Hamburg should follow the tracks")
	}
	const date = "20261223"
	const key = date + "/1"
	u := &Update{trip: &gtfs.TripUpdate{Trip: &gtfs.TripDescriptor{TripId: proto.String("1"), StartDate: proto.String(date), RouteId: proto.String("a")},
		StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{{StopId: proto.String("y"), StopSequence: proto.Uint32(1), Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(300)}}}}}
	feed := &Realtime{Timestamp: time.Now().Unix(), Updates: map[string]*Update{key: u, date + "/2": u}}
	matched := n.iceUpdates(feed)
	if matched == nil || len(matched.Updates) != 1 {
		t.Fatal("national predictions not isolated by mode")
	}
	day, _ := time.ParseInLocation("20060102", date, berlin)
	midnight := serviceStart(day) + 86400
	rides := n.window(matched, midnight, midnight)
	if len(rides) != 2 || !rides[0].Calls[1].Live || rides[0].Calls[1].Arr != midnight+4500 {
		t.Fatal("incorrect arrival after midnight")
	}
	u.Cancelled = true
	if len(n.window(n.iceUpdates(feed), midnight, midnight)) != 1 {
		t.Fatal("cancelled ICE still visible")
	}
	u.trip.StopTimeUpdate[0].StopId = proto.String("unknown")
	if n.iceUpdates(feed) != nil {
		t.Fatal("matched incompatible stops")
	}
}

func TestICETrackChoice(t *testing.T) {
	a, b, c := Point{52, 9}, Point{52, 9.5}, Point{52, 10}
	bend := Point{52.1, 9.5}
	stations := []Station{{Point: a}, {Point: c}, {Point: Point{53, 10}}}
	graph := buildGraph([]trackSegment{
		{[]string{"ICE 18"}, []Point{a, bend, c}},
		{[]string{"IC 2"}, []Point{a, b, c}},
	}, stations)
	if path := graph.between("ICE 18", 0, 1, stations); len(path) != 3 || path[1] != bend {
		t.Fatal("ignored line-specific geometry", path)
	}
	if path := graph.between("ICE 18", 0, 2, stations); len(path) > 0 {
		t.Fatal("invented a track to an unserved stop")
	}
}

func TestICETransferBetweenLocalStops(t *testing.T) {
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	const date = "20261223"
	day, _ := time.ParseInLocation("20060102", date, berlin)
	stops := []Station{{Name: "Start", Point: Point{52.51, 13.4}}, {Name: "Berlin Hbf", Point: Point{52.525, 13.369}}, {Name: "Hamburg Hbf", Point: Point{53.552, 10.007}}, {Name: "End", Point: Point{53.5, 10.1}}}
	for i, key := range []string{"berlin", "ice", "hamburg"} {
		mode := []string{"s", "ice", "bus"}[i]
		dep := int32(i * 1000)
		t := &Trip{id: "1", route: Route{mode: mode}, service: &Service{exceptions: map[string]bool{date: true}}, times: []Timing{
			{stop: &Platform{station: 0}, dep: dep, arr: dep}, {stop: &Platform{station: 1}, dep: dep + 500, arr: dep + 500},
		}}
		n := &Network{stations: stops[i : i+2], trips: []*Trip{t}}
		n.linkPaths(nil)
		cities[key].network.Store(n)
	}
	view := cities.snapshot("all")
	trips := journeys(view, 0, 3, serviceStart(day))
	if len(trips) != 1 || len(trips[0]) != 3 || trips[0][1].Lines.Mode != "ice" {
		t.Fatal("lost ICE connection between two local stops", trips)
	}
}
