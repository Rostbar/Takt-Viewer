package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A trip can reach the city only after several outer stops. A second trip
// interleaved into the same file must not affect its count or geometry.
func TestLocalTimetable(t *testing.T) {
	files := map[string]string{
		"calendar":       "service_id,start_date,end_date,sunday,monday,tuesday,wednesday,thursday,friday,saturday\ns,20260101,20261231,1,1,1,1,1,1,1",
		"calendar_dates": "service_id,date,exception_type",
		"routes":         "route_id,route_short_name,route_type\nr,10,3",
		"trips":          "trip_id,service_id,route_id,trip_headsign,shape_id\na,s,r,Finish,local\nb,s,r,Finish,outer",
		"stops": `stop_id,stop_name,stop_lat,stop_lon,parent_station
x,Start,53,8,
de:02000:1,City,53,8.2,
y,Finish,53,8.3,`,
		"stop_times": `trip_id,stop_id,stop_sequence,arrival_time,departure_time,pickup_type,drop_off_type
a,x,0,23:55:00,23:55:00,,1
b,x,0,23:56:00,23:56:00,,
a,y,2,24:12:00,24:12:00,1,
b,y,1,24:13:00,24:13:00,,
a,de:02000:1,1,24:03:00,24:04:00,,`,
		"shapes": `shape_id,shape_pt_lat,shape_pt_lon,shape_pt_sequence
local,53,8,0
outer,53,8,0
local,53,8.2,2
local,53.01,8.1,1
outer,53,8.3,1
local,53,8.3,3`,
	}
	path := writeTimetable(t, files)
	n, err := loadNetwork(path, "de:02000:", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.trips) != 1 || len(n.stations) != 3 {
		t.Fatal("unexpected region filter", len(n.trips), len(n.stations))
	}
	trip := n.trips[0]
	if trip.id != "a" || len(trip.times) != 3 || cap(trip.times) != 3 || trip.times[1].stop.name != "City" || trip.times[2].arr != 87120 {
		t.Fatal("incorrect stop order or allocation", trip)
	}
	if len(trip.path.points) != 4 || trip.path.points[1] != (Point{53.01, 8.1}) {
		t.Fatal("missing route geometry", trip.path)
	}
}

func writeTimetable(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "example.zip")
	var file bytes.Buffer
	z := zip.NewWriter(&file)
	for name, text := range files {
		w, err := z.Create(name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, file.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
