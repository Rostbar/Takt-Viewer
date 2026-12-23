package main

import (
	"testing"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

func TestVBNPlatformTranslation(t *testing.T) {
	service := &Service{exceptions: map[string]bool{"20261222": true, "20261223": false}}
	trip := &Trip{id: "45", route: Route{id: "12_0"}, service: service, times: []Timing{
		{seq: 0, dep: 86460, stop: &Platform{id: "platform-A"}},
		{seq: 1, dep: 86520, stop: &Platform{id: "platform-B"}},
		{seq: 3, dep: 86580, stop: &Platform{id: "platform-C"}},
	}}
	desc := &gtfs.TripDescriptor{TripId: proto.String("45"), RouteId: proto.String("12_0"),
		StartDate: proto.String("20261223"), StartTime: proto.String("00:01:00")}
	stop := &gtfs.TripUpdate_StopTimeUpdate{
		StopSequence: proto.Uint32(3), StopId: proto.String("area-C"),
		Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(85)},
	}
	source := &Update{trip: &gtfs.TripUpdate{Trip: desc, StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{stop}}}
	rt := &Realtime{Timestamp: 123, Updates: map[string]*Update{"20261223/45": source}}
	net := &Network{trips: []*Trip{trip}}
	result := net.matchVBN(rt)
	u := result.Updates["20261222/45"]
	if u == nil || result.Timestamp != rt.Timestamp || u.trip.Trip.GetStartTime() != "24:01:00" {
		t.Fatal("wrong service day or timestamp")
	}
	if desc.GetStartDate() != "20261223" || stop.GetStopId() != "area-C" {
		t.Fatal("modified original realtime feed")
	}
	calls := u.Apply([]Call{
		{Seq: 0, StopID: "platform-A", Arr: 86460, Dep: 86460},
		{Seq: 1, StopID: "platform-B", Arr: 86520, Dep: 86520},
		{Seq: 3, StopID: "platform-C", Arr: 86580, Dep: 86580},
	}, 0)
	if calls[1].Live || !calls[2].Live || calls[2].Arr != 86580+85 {
		t.Fatal("incorrect assignment of sparse update", calls)
	}
	reject := func(reason string) {
		t.Helper()
		if len(net.matchVBN(rt).Updates) > 0 {
			t.Errorf("accepted %s", reason)
		}
	}
	stop.StopSequence = proto.Uint32(2)
	reject("unknown stop sequence")
	stop.StopSequence = nil
	reject("missing stop sequence")
	source.trip.StopTimeUpdate = nil
	source.Cancelled = true
	if u := net.matchVBN(rt).Updates["20261222/45"]; u == nil || !u.Cancelled {
		t.Fatal("cancellation lost")
	}
	trip.route.id = "different"
	reject("different route")
	trip.route.id = "12_0"
	trip.times[0].dep = 86490
	reject("different departure time")
	trip.times[0].dep = 60
	reject("inactive calendar day")
	service.exceptions["20261223"] = true
	if u := net.matchVBN(rt).Updates["20261223/45"]; u == nil || !u.Cancelled {
		t.Fatal("ordinary calendar day mismatch")
	}
}
