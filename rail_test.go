package main

import (
	"testing"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

// The two schedules use different trip IDs, stop IDs, stop sequences and
// precision. Include an after-midnight timing on the original service day.
func TestHamburgRailTranslation(t *testing.T) {
	const date = "20270101"
	service := &Service{exceptions: map[string]bool{date: true}}
	stopA, stopB := Point{53.55, 10.00}, Point{53.58, 10.01}
	source := &Trip{id: "rv", service: service, route: Route{id: "region", line: "S1"},
		times: []Timing{
			{stop: &Platform{id: "a", pos: stopA}, seq: 0, arr: 86340, dep: 86340},
			{stop: &Platform{id: "b", pos: stopB}, seq: 1, arr: 86520, dep: 86520},
		}}
	target := &Trip{id: "hh", service: service, route: Route{id: "hvv", line: "S 1", mode: "s"},
		times: []Timing{
			{stop: &Platform{id: "local-a", pos: stopA}, seq: 12, arr: 86370, dep: 86370},
			{stop: &Platform{id: "local-b", pos: stopB}, seq: 18, arr: 86532, dep: 86550},
		}}
	update := &Update{trip: &gtfs.TripUpdate{
		Trip: &gtfs.TripDescriptor{TripId: proto.String("rv"), StartDate: proto.String(date)},
		StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{{
			StopSequence: proto.Uint32(1), StopId: proto.String("b"),
			Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(85)},
		}},
	}}
	index := &RailIndex{trips: map[string]*Trip{"rv": source}}
	net := &Network{trips: []*Trip{target}}
	rt := &Realtime{Timestamp: 123, Updates: map[string]*Update{date + "/rv": update}}
	result := index.match(net, rt)
	translated := result.Updates[date+"/hh"]
	if result.Timestamp != rt.Timestamp || !translated.Matches("hvv") || translated.trip.Trip.GetTripId() != "hh" {
		t.Fatal("missing or misidentified hvv trip")
	}
	calls := translated.Apply([]Call{{Seq: 12, StopID: "local-a", Arr: 86370, Dep: 86370}, {Seq: 18, StopID: "local-b", Arr: 86532, Dep: 86550}}, 0)
	if calls[0].Live || !calls[1].Live || calls[1].Arr != 86532+85 {
		t.Fatal("expected second stop delay applied to the hvv schedule", calls)
	}
	if update.trip.GetTrip().GetTripId() != "rv" || update.trip.StopTimeUpdate[0].GetStopId() != "b" {
		t.Fatal("source feed was mutated")
	}

	assertRejected := func(reason string) {
		t.Helper()
		if len(index.match(net, rt).Updates) > 0 {
			t.Errorf("accepted %s", reason)
		}
	}
	update.trip.StopTimeUpdate[0].StopId = proto.String("a")
	assertRejected("wrong sequence for stop")
	update.trip.StopTimeUpdate[0].StopSequence = nil
	source.times[1].stop.id = "a"
	assertRejected("ambiguous stop on a loop")
	source.times[1].stop.id = "b"
	update.trip.StopTimeUpdate = nil
	update.Cancelled = true
	if u := index.match(net, rt).Updates[date+"/hh"]; u == nil || !u.Cancelled {
		t.Fatal("cancellation lost")
	}
	target.service = &Service{exceptions: map[string]bool{date: false}}
	assertRejected("inactive hvv service")
	target.service = service
	target.times[1].stop.pos[1] += 0.01
	assertRejected("different destination")
	target.times[1].stop.pos = stopB
	target.times[0].dep += 60
	assertRejected("different departure time")
	target.times[0].dep -= 60
	duplicate := *target
	duplicate.id = "other"
	net.trips = append(net.trips, &duplicate)
	assertRejected("ambiguous trip")
}
