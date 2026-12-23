package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCompactCologne(t *testing.T) {
	dir := t.TempDir()
	input, target := filepath.Join(dir, "national.zip"), filepath.Join(dir, "koeln-nv.zip")
	tables := map[string]string{
		"agency":         "agency_id,agency_name,agency_url,agency_timezone,agency_lang\n1,Verkehrsverbund Rhein-Sieg,,,\n2,Other,,,",
		"routes":         "route_long_name,route_short_name,agency_id,route_type,route_id\n,1,1,0,a\n,1,2,0,b",
		"trips":          "route_id,service_id,trip_id\na,1,x\nb,1,xx",
		"stops":          "stop_name,parent_station,stop_id,stop_lat,stop_lon,location_type\nParent,,p,51,7,1\nPlatform,p,q,51,7,\nOther,,s,51,8,\nTerminus,,r,51,6,",
		"stop_times":     "trip_id,arrival_time,departure_time,stop_id,stop_sequence,pickup_type,drop_off_type\nx,08:00:00,08:00:00,q,0,,\nxx,08:00:00,08:00:00,s,0,,\nx,09:00:00,09:00:00,r,1,,",
		"calendar":       "monday,tuesday,wednesday,thursday,friday,saturday,sunday,start_date,end_date,service_id\n1,1,1,1,1,1,1,20261201,20261231,1",
		"calendar_dates": "service_id,date,exception_type",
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
	if err := compactCologne(input, target); err != nil {
		t.Fatal(err)
	}
	// An incomplete update must leave the previous subset intact.
	delete(tables, "stop_times")
	write()
	if err := compactCologne(input, target); err == nil {
		t.Fatal("missing stop times accepted")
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
		"stops":      {"stop_id", "pqr"},
		"stop_times": {"trip_id", "xx"},
		"trips":      {"trip_id", "x"},
		"agency":     {"agency_id", "1"},
		"routes":     {"route_id", "a"},
	}
	for name, check := range checks {
		var got string
		err := a.read(name, check[0], func(row []string) { got += row[0] })
		if err != nil || got != check[1] {
			t.Fatalf("%s returned %q, want %q (%v)", name, got, check[1], err)
		}
	}
}
