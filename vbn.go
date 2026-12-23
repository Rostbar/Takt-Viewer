package main

import (
	"fmt"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

// VBN's Connect feed identifies stop areas. The local timetable uses
// platforms. Check the trip, route, departure, service day and complete
// sequence of reported stops before translating any platform IDs.
func (n *Network) matchVBN(rt *Realtime) *Realtime {
	byTrip := make(map[string][]*Update, len(rt.Updates))
	for _, u := range rt.Updates {
		id := u.trip.GetTrip().GetTripId()
		byTrip[id] = append(byTrip[id], u)
	}
	result := &Realtime{Timestamp: rt.Timestamp, Updates: make(map[string]*Update)}
	for _, t := range n.trips {
		for _, u := range byTrip[t.id] {
			mapped := vbnUpdate(t, u)
			if mapped != nil {
				result.Updates[mapped.trip.Trip.GetStartDate()+"/"+t.id] = mapped
			}
		}
	}
	return result
}

func vbnUpdate(t *Trip, u *Update) *Update {
	desc := u.trip.GetTrip()
	if desc.GetRouteId() != t.route.id || len(t.times) == 0 {
		return nil
	}
	day, err := time.Parse("20060102", desc.GetStartDate())
	start := seconds(desc.GetStartTime())
	if err != nil || start < 0 {
		return nil
	}

	// A scheduled 24:xx departure may be reported as 00:xx on the next
	// calendar day. Resolve the service day before checking its exceptions.
	dep := t.times[0].dep
	if dep == start+86400 {
		day = day.AddDate(0, 0, -1)
	} else if dep != start {
		return nil
	}
	date := day.Format("20060102")
	if !t.service.active(date, day.Weekday()) {
		return nil
	}

	trip := proto.Clone(u.trip).(*gtfs.TripUpdate)
	trip.Trip.StartDate = proto.String(date)
	if dep != start {
		trip.Trip.StartTime = proto.String(fmt.Sprintf("%02d:%02d:%02d", dep/3600, dep/60%60, dep%60))
	}
	i := 0
	for _, stop := range trip.StopTimeUpdate {
		if stop.StopSequence == nil {
			return nil
		}
		seq := stop.GetStopSequence()
		for i < len(t.times) && uint32(t.times[i].seq) < seq {
			i++
		}
		if i == len(t.times) || uint32(t.times[i].seq) != seq {
			return nil
		}
		stop.StopId = proto.String(t.times[i].stop.id)
		i++
	}
	return &Update{Cancelled: u.Cancelled, trip: trip}
}
