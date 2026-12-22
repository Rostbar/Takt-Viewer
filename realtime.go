package main

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"
)

type Realtime struct {
	Timestamp int64
	Updates   map[string]*Update
}

type Update struct {
	Cancelled bool
	trip      *gtfs.TripUpdate
}

func (u *Update) Matches(routeID string) bool {
	if u == nil {
		return false
	}
	id := u.trip.GetTrip().GetRouteId()
	return id == "" || id == routeID
}

func fetchRealtime(etag string) (*Realtime, string, error) {
	req, err := http.NewRequest(http.MethodGet, "https://production.gtfsrt.vbb.de/data", nil)
	if err != nil {
		return nil, etag, err
	}
	req.Header.Set("User-Agent", "BerlinFahrtenkarte/1.0 (local transit viewer)")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	// Go's default transport requests and decodes gzip automatically.
	client := http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, etag, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified || res.StatusCode == http.StatusNoContent {
		return nil, etag, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, etag, fmt.Errorf("VBB-Echtzeitdaten: %s", res.Status)
	}
	const maxSize = 64 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return nil, etag, err
	}
	if len(raw) > maxSize {
		return nil, etag, fmt.Errorf("VBB-Echtzeitdaten zu groß")
	}
	rt, err := decodeRealtime(raw)
	if err != nil {
		return nil, etag, err
	}
	return rt, res.Header.Get("ETag"), nil
}

func decodeRealtime(raw []byte) (*Realtime, error) {
	var feed gtfs.FeedMessage
	if err := proto.Unmarshal(raw, &feed); err != nil {
		return nil, err
	}
	if feed.Header.GetTimestamp() == 0 || feed.Header.GetIncrementality() != gtfs.FeedHeader_FULL_DATASET {
		return nil, fmt.Errorf("VBB-Echtzeitdaten unvollständig")
	}
	rt := &Realtime{
		Timestamp: int64(feed.Header.GetTimestamp()),
		Updates:   make(map[string]*Update, len(feed.Entity)),
	}
	// DELETED was added after the release of the Go 1.19-compatible bindings.
	const deletedTrip gtfs.TripDescriptor_ScheduleRelationship = 7
	for _, entity := range feed.Entity {
		trip := entity.GetTripUpdate()
		desc := trip.GetTrip()
		if entity.GetIsDeleted() || desc.GetTripId() == "" || len(desc.GetStartDate()) != 8 {
			continue
		}
		rel := desc.GetScheduleRelationship()
		cancelled := rel == gtfs.TripDescriptor_CANCELED || rel == deletedTrip
		if !cancelled && rel != gtfs.TripDescriptor_SCHEDULED {
			continue
		}
		key := desc.GetStartDate() + "/" + desc.GetTripId()
		if prev := rt.Updates[key]; prev == nil || prev.trip.GetTimestamp() <= trip.GetTimestamp() {
			rt.Updates[key] = &Update{Cancelled: cancelled, trip: trip}
		}
	}
	return rt, nil
}

// VBB fills missing events with scheduled timestamps. An explicit delay
// (including zero) or a changed time identifies a real prediction.
func eventDelay(event *gtfs.TripUpdate_StopTimeEvent, scheduled int, base int64) (int, bool) {
	if event == nil {
		return 0, false
	}
	if event.Time != nil {
		delay := int(event.GetTime()-base) - scheduled
		return delay, delay != 0 || event.Delay != nil
	}
	return int(event.GetDelay()), event.Delay != nil
}

func sameStop(a, b string) bool {
	if a == b {
		return true
	}
	// Different platforms can share the same German national stop identifier.
	if !strings.HasPrefix(a, "de:") || !strings.HasPrefix(b, "de:") {
		return false
	}
	groupA, groupB := strings.SplitN(a, ":", 4), strings.SplitN(b, ":", 4)
	return len(groupA) >= 3 && len(groupB) >= 3 && slices.Equal(groupA[:3], groupB[:3])
}

func findCall(calls []Call, first int, stop *gtfs.TripUpdate_StopTimeUpdate) int {
	id := stop.GetStopId()
	for i := first; i < len(calls); i++ {
		call := calls[i]
		if stop.StopSequence != nil && call.Seq != int(stop.GetStopSequence()) {
			continue
		}
		if id == "" && stop.StopSequence != nil || id != "" && sameStop(call.StopID, id) {
			return i
		}
	}
	return -1
}

// Apply keeps the original GTFS times intact for future updates and for
// displaying delays. Call times are in seconds relative to the Unix base.
func (u *Update) Apply(calls []Call, base int64) []Call {
	if u == nil || u.Cancelled {
		return calls
	}
	// A feed entry without a sequence can refer to an extra, operator-internal
	// stop. Never interpret a missing sequence as VBB's first stop (number 0).
	at := make([]*gtfs.TripUpdate_StopTimeUpdate, len(calls))
	first := 0
	for _, stop := range u.trip.GetStopTimeUpdate() {
		if i := findCall(calls, first, stop); i >= 0 {
			at[i] = stop
			first = i + 1
		}
	}
	out := slices.Clone(calls)
	delay, live := int(u.trip.GetDelay()), u.trip.Delay != nil
	for i, call := range calls {
		stop := at[i]
		relation := stop.GetScheduleRelationship()
		switch relation {
		case gtfs.TripUpdate_StopTimeUpdate_NO_DATA:
			delay, live = 0, false
		case gtfs.TripUpdate_StopTimeUpdate_SKIPPED:
			out[i].Skipped = true
			// A bypassed stop must not delay the next actual arrival.
			if i > 0 {
				out[i].Arr, out[i].Dep = out[i-1].Dep, out[i-1].Dep
			}
			continue
		}
		arr, dep := delay, delay
		if relation == gtfs.TripUpdate_StopTimeUpdate_SCHEDULED {
			a, hasArrival := eventDelay(stop.GetArrival(), call.Arr, base)
			d, hasDeparture := eventDelay(stop.GetDeparture(), call.Dep, base)
			if hasArrival {
				arr, dep, live = a, a, true
			}
			if hasDeparture {
				if !hasArrival {
					arr = d
				}
				dep, live = d, true
			}
			delay = dep
		}
		out[i].Live = live
		out[i].Arr = call.Arr + arr
		if i > 0 {
			out[i].Arr = max(out[i].Arr, out[i-1].Dep)
		}
		out[i].Dep = max(out[i].Arr, call.Dep+dep)
	}
	return out
}
