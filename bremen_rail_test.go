package main

import (
	"testing"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

func TestBremenRail(t *testing.T) {
	const date = "20270101"
	a := &Platform{id: "1", name: "Bremen Hbf", group: "1", station: -1}
	b := &Platform{id: "2", name: "Verden(Aller)", group: "2", station: -1}
	src := &Trip{id: "12", route: Route{id: "r", line: "RS1", mode: "s"}, service: &Service{exceptions: map[string]bool{date: true}}, times: []Timing{
		{stop: a, seq: 0, arr: 600, dep: 600, noAlight: true}, {stop: b, seq: 1, arr: 900, dep: 900, noBoard: true},
	}}
	index := RailIndex{bremen: map[string]*Trip{"12": src}}
	trips := index.bremenTrips()
	net := Network{trips: trips}
	net.indexStations()
	net.linkPaths(nil)
	if a.station != -1 || a.id != "1" || trips[0].id != "rv:12" || trips[0].head != "Verden(Aller)" || trips[0].times[0].stop.group != "rv:1" || len(net.stations) != 2 {
		t.Fatal("station indexing leaked into reference feed or produced incorrect stations")
	}
	event := &gtfs.TripUpdate_StopTimeUpdate{StopSequence: proto.Uint32(1), StopId: proto.String("2"), Arrival: &gtfs.TripUpdate_StopTimeEvent{Delay: proto.Int32(85)}}
	u := &Update{trip: &gtfs.TripUpdate{Trip: &gtfs.TripDescriptor{TripId: proto.String("12"), StartDate: proto.String(date)}, StopTimeUpdate: []*gtfs.TripUpdate_StopTimeUpdate{event}}}
	rt := &Realtime{Updates: map[string]*Update{date + "/12": u}}
	translated := index.bremenUpdates(rt)[date+"/rv:12"]
	if translated == nil || translated.trip.GetTrip().GetTripId() != "rv:12" || event.GetStopId() != "2" {
		t.Fatal("wrong regional trip ID or mutation of shared update")
	}
	calls := translated.Apply([]Call{{StopID: trips[0].times[1].stop.id, Seq: 1, Arr: 900, Dep: 900}}, 0)
	if calls[0].Arr != 985 || !calls[0].Live || !trips[0].times[1].noBoard || !trips[0].times[0].noAlight {
		t.Fatal("prediction or boarding rules lost")
	}
	event.StopId = proto.String("3")
	if len(index.bremenUpdates(rt)) != 0 {
		t.Fatal("accepted update from a different stop")
	}
}
