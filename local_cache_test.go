package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

func TestCompactLocal(t *testing.T) {
	dir := t.TempDir()
	input, target := filepath.Join(dir, "national.zip"), filepath.Join(dir, "local-nv.zip")
	tables := map[string]string{
		"agency":         "agency_id,agency_name,agency_url,agency_timezone,agency_lang\n1,Verkehrsverbund Rhein-Sieg,,,\n2,Other,,,\n3,Stadtwerke München,,,\n4,Münchner Verkehrs- und Tarifverbund,,,\n5,Dortmunder Stadtwerke DSW,,,",
		"routes":         "route_long_name,route_short_name,agency_id,route_type,route_id\n,1,1,0,a\n,1,2,0,b\n,U3,3,1,c\n,221,4,3,d\n,HB2,5,7,e\n,U43,5,0,f",
		"trips":          "route_id,service_id,trip_id\na,1,x\nb,1,xx\nc,1,u\nd,1,m\ne,1,h\nf,1,l",
		"stops":          "stop_name,parent_station,stop_id,stop_lat,stop_lon,location_type\nParent,,p,51,7,1\nPlatform,p,q,51,7,\nOther,,s,51,8,\nTerminus,,r,51,6,\nMunich,,h,48.14,11.56,\nEast,,i,48.13,11.60,\nDortmund,,j,51.52,7.46,\nCampus,,k,51.49,7.42,",
		"stop_times":     "trip_id,arrival_time,departure_time,stop_id,stop_sequence,pickup_type,drop_off_type\nx,08:00:00,08:00:00,q,0,,\nxx,08:00:00,08:00:00,s,0,,\nx,09:00:00,09:00:00,r,1,,\nu,10:00:00,10:00:00,h,0,,\nu,10:05:00,10:05:00,i,1,,\nm,11:00:00,11:00:00,i,0,,\nm,11:05:00,11:05:00,h,1,,\nh,12:00:00,12:00:00,j,0,,\nh,12:05:00,12:05:00,k,1,,\nl,12:00:00,12:00:00,k,0,,\nl,12:05:00,12:05:00,j,1,,",
		"calendar":       "monday,tuesday,wednesday,thursday,friday,saturday,sunday,start_date,end_date,service_id\n1,1,1,1,1,1,1,20261201,20261231,1",
		"calendar_dates": "service_id,date,exception_type",
	}
	tables["agency"] += "\n6,Hamburger Verkehrsverbund,,,"
	tables["routes"] += "\n,5,6,3,n\n,U3,6,1,o\n,62,6,4,z"
	tables["stops"] += "\nHamburg,,t,53.55,9.95,\nPier,,v,53.56,9.96,"
	for _, id := range []string{"n", "o", "z"} {
		tables["trips"] += "\n" + id + ",1," + id
		tables["stop_times"] += "\n" + id + ",13:00:00,13:00:00,t,0,,\n" + id + ",13:05:00,13:05:00,v,1,,"
	}
	write := func() {
		t.Helper()
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for name, rows := range tables {
			w, err := z.Create(name + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(rows)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if err := compactLocal(input, target); err != nil {
		t.Fatal(err)
	}
	// An incomplete update must leave the previous subset intact.
	delete(tables, "stop_times")
	write()
	if err := compactLocal(input, target); err == nil {
		t.Fatal("missing stop times accepted")
	}
	table, err := readNational(target, localTransit)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"x": "tram", "u": "u", "m": "bus", "h": "h", "l": "u", "n": "bus", "o": "u", "z": "ferry"} {
		if tr := table.trips[id]; tr == nil || tr.route.mode != want {
			t.Fatalf("missing %s in shared local timetable", want)
		}
	}
	// Hamburg's local updates must coexist with regional rail. Even an
	// identical line number and timetable must not turn a bus into a ferry.
	hh := newCities(dir)["hamburg"]
	if hh.local == nil || hh.rail == nil || !hh.isHamburg {
		t.Fatal("Hamburg must use both local transit and hvv rail matching")
	}
	ferry := *table.trips["z"]
	ferry.id = "hvv-ferry"
	bus := ferry
	bus.id, bus.route.mode = "hvv-bus", "bus"
	net := &Network{trips: []*Trip{&ferry, &bus}}
	update := &Update{trip: &gtfs.TripUpdate{
		Trip: &gtfs.TripDescriptor{TripId: proto.String("z")},
		StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{{
			StopId: proto.String("v"), Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(90)},
		}},
	}}
	now := time.Now().Unix()
	rt := &Realtime{Timestamp: now, Updates: map[string]*Update{"20261225/z": update}}
	net.realtime.Store(matchNational(table.trips, net, rt, true))
	net.regional.Store(&Realtime{Timestamp: now, Updates: map[string]*Update{"20261225/rail": {Cancelled: true}}})
	updates := net.currentFeed().Updates
	if len(updates) != 2 || updates["20261225/hvv-ferry"] == nil || updates["20261225/rail"] == nil {
		t.Fatalf("unexpected combined updates: %v", updates)
	}
	z, err := zip.OpenReader(target)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	a := archive{}
	for _, f := range z.File {
		a[f.Name] = f
	}
	checks := map[string][2]string{
		"stops":      {"stop_id", "pqrhijktv"},
		"stop_times": {"trip_id", "xxuummhhllnnoozz"},
		"trips":      {"trip_id", "xumhlnoz"},
		"agency":     {"agency_id", "13456"},
		"routes":     {"route_id", "acdefnoz"},
	}
	for name, check := range checks {
		var got string
		err := a.read(name, check[0], func(row []string) { got += row[0] })
		if err != nil || got != check[1] {
			t.Fatalf("%s returned %q, want %q (%v)", name, got, check[1], err)
		}
	}
}
