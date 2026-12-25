package main

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

func villageBus(id, date, departure string) *Trip {
	dep := seconds(departure)
	return &Trip{
		id: id, route: Route{id: "bus", line: "575", mode: "bus"}, head: "Bremerhaven",
		service: &Service{exceptions: map[string]bool{date: true}},
		times: []Timing{
			{stop: &Platform{station: 0}, arr: dep, dep: dep, seq: 1},
			{stop: &Platform{station: 1}, arr: dep + 1800, dep: dep + 1800, seq: 2},
		},
		path: &Path{points: []Point{{53.43, 8.82}, {53.54, 8.59}}, indices: []int{0, 1}},
	}
}

func villageView(trips ...*Trip) *mapView {
	return &mapView{
		stations: []Station{{Name: "Bremerhaven", Region: "bremen"}, {Name: "Beverstedt Rathaus", Region: "bremen"}},
		regions:  []regionView{{key: "bremen", prefix: "bremen/", stations: []int{1, 0}, net: &Network{trips: trips}, feed: &Realtime{}}},
	}
}

func TestLaterDepartures(t *testing.T) {
	day := time.Date(2026, 12, 25, 0, 0, 0, 0, berlin)
	now := int(day.Unix()) + 12*3600
	// Sunday trip departing after midnight on Monday should sort alongside Monday's buses.
	v := villageView(villageBus("late", "20261227", "24:10:00"), villageBus("next", "20261229", "05:10:00"))
	for i := 9; i >= 1; i-- {
		v.regions[0].net.trips = append(v.regions[0].net.trips, villageBus(strconv.Itoa(i), "20261228", "0"+strconv.Itoa(i)+":10:00"))
	}
	if got := v.departureBoard(1, now, false, false); len(got) != 0 {
		t.Fatal("default window changed", got)
	}
	if got := v.departureBoard(1, now, true, true); len(got) != 0 {
		t.Fatal("found a bus in ICE mode", got)
	}
	got := v.departureBoard(1, now, false, true)
	if len(got) != 6 || got[0].ID != "bremen/20261227/late" || got[5].ID != "bremen/20261228/5" {
		t.Fatal("incorrect day, limit, or order", got)
	}
	for _, d := range got {
		if j := v.ride(d.ID); j == nil || j.Stops[0].Station != 1 || j.Start != d.Dep {
			t.Fatal("cannot open departure", d, j)
		}
	}
	if got := v.departureBoard(1, now+3*86400-11*3600, false, true); len(got) != 2 {
		t.Fatal("non-empty normal board was extended", got)
	}
	if got := v.departureBoard(0, now, false, true); len(got) != 0 {
		t.Fatal("terminal arrival listed as departure", got)
	}
}

func TestLaterBoardingRestrictions(t *testing.T) {
	day := time.Date(2026, 12, 25, 0, 0, 0, 0, berlin)
	now := int(day.Unix()) + 12*3600
	const date = "20261225"
	blocked := villageBus("alight", date, "15:00:00")
	blocked.times[0].noBoard = true
	v := villageView(blocked, villageBus("skip", date, "15:15:00"), villageBus("cancel", date, "15:30:00"), villageBus("live", date, "16:00:00"), villageBus("tomorrow", "20261226", "01:00:00"))
	v.regions[0].feed.Updates = map[string]*Update{
		date + "/cancel": {Cancelled: true},
		date + "/skip":   {trip: &gtfs.TripUpdate{StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{{StopSequence: proto.Uint32(1), ScheduleRelationship: gtfs.TripUpdate_StopTimeUpdate_SKIPPED.Enum()}}}},
		date + "/live":   {trip: &gtfs.TripUpdate{Delay: proto.Int32(120)}},
	}
	board := v.departureBoard(1, now, false, true)
	if len(board) != 1 || !board[0].Live || board[0].Delay != 120 || board[0].Dep != now+4*3600+120 {
		t.Fatal("incorrect same-day departures or live updates", board)
	}
	if got := villageView(villageBus("outside", "20270102", "13:00:00")).departureBoard(1, now, false, true); len(got) != 0 {
		t.Fatal("lookahead exceeded a week", got)
	}
}

func TestLaterDepartureAPI(t *testing.T) {
	cities := newCities(t.TempDir())
	for _, c := range cities {
		c.start.Do(func() {})
	}
	date := time.Now().In(berlin).AddDate(0, 0, 2).Format("20060102")
	cities["bremen"].network.Store(&Network{stations: []Station{{Name: "Beverstedt Rathaus"}, {Name: "Bremerhaven"}}, trips: []*Trip{villageBus("bus", date, "12:50:00")}})
	for _, test := range []struct {
		query string
		want  int
	}{{"", 0}, {"&later=0", 0}, {"&later=1", 1}} {
		req := httptest.NewRequest("GET", "/api/departures?city=all&station=0"+test.query, nil)
		rec := httptest.NewRecorder()
		cities.api(rec, req)
		var got []Departure
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got == nil || len(got) != test.want {
			t.Fatal(test.query, rec.Code, rec.Body.String())
		}
	}
}
