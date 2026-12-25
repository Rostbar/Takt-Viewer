package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var berlin, _ = time.LoadLocation("Europe/Berlin")
var lastRequest atomic.Int64

func fresh(rt *Realtime) bool {
	return rt != nil && time.Since(time.Unix(rt.Timestamp, 0)) < 3*time.Minute
}

func (n *Network) currentFeed() *Realtime {
	feed, rail := n.realtime.Load(), n.regional.Load()
	if !fresh(feed) {
		feed = &Realtime{}
	}
	if !fresh(rail) {
		return feed
	}
	if len(feed.Updates) == 0 {
		return rail
	}
	result := &Realtime{Timestamp: max(feed.Timestamp, rail.Timestamp), Updates: maps.Clone(feed.Updates)}
	maps.Copy(result.Updates, rail.Updates)
	return result
}

// GTFS counts seconds from noon minus twelve hours, including on DST changes.
func serviceStart(day time.Time) int {
	return int(time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, berlin).Unix()) - 12*3600
}

func (t *Trip) instance(date string, start int, u *Update) *Ride {
	calls := make([]Call, len(t.times))
	for i, c := range t.times {
		calls[i] = Call{Station: c.stop.station, StopID: c.stop.id, Seq: int(c.seq), Arr: start + int(c.arr), Dep: start + int(c.dep),
			Point: c.stop.pos, Index: t.path.indices[i], NoBoard: c.noBoard, NoAlight: c.noAlight}
	}
	return &Ride{ID: date + "/" + t.id, Line: t.route.line, Mode: t.route.mode, Head: t.head,
		Trip: t, Start: start, Calls: u.Apply(calls, 0)}
}

func limits(calls []Call) (int, int) {
	first, last := 0, len(calls)-1
	for first <= last && calls[first].Skipped {
		first++
	}
	for last >= first && calls[last].Skipped {
		last--
	}
	return first, last
}

// Take one consistent realtime snapshot for a whole map or journey query.
func (net *Network) window(feed *Realtime, from, to int) []*Ride {
	day := time.Unix(int64(from), 0).In(berlin)
	var rides []*Ride
	for diff := -1; diff <= 1; diff++ {
		d := day.AddDate(0, 0, diff)
		start := serviceStart(d)
		if start > to+3600 {
			continue
		}
		date := d.Format("20060102")
		prefix := date + "/"
		for _, t := range net.trips {
			if !t.service.active(date, d.Weekday()) {
				continue
			}
			u := feed.Updates[prefix+t.id]
			if u != nil && !u.Matches(t.route.id) {
				u = nil
			}
			if u != nil && u.Cancelled {
				continue
			}
			if u == nil && (start+int(t.times[0].dep) > to || start+int(t.times[len(t.times)-1].arr) < from) {
				continue
			}
			ride := t.instance(date, start, u)
			first, last := limits(ride.Calls)
			if first < last && ride.Calls[first].Dep <= to && ride.Calls[last].Arr >= from {
				rides = append(rides, ride)
			}
		}
	}
	return rides
}

type StopTime struct {
	Station, Arr, Dep, Index, Delay int
	Live                            bool
}

type Journey struct {
	ID, Line, Mode, Head string
	Start                int
	Stops                []StopTime
	Path                 []Point
}

func (r *Ride) section(first, last int) Journey {
	offset := r.Calls[first].Index
	result := Journey{ID: r.ID, Line: r.Line, Mode: r.Mode, Head: r.Head, Start: r.Calls[first].Dep,
		Path: r.Trip.path.points[offset : r.Calls[last].Index+1]}
	for i := first; i <= last; i++ {
		c := r.Calls[i]
		if c.Skipped {
			continue
		}
		delta := c.Dep - r.Start - int(r.Trip.times[i].dep)
		if i == last {
			delta = c.Arr - r.Start - int(r.Trip.times[i].arr)
		}
		result.Stops = append(result.Stops, StopTime{c.Station, c.Arr, c.Dep, c.Index - offset, delta, c.Live})
	}
	return result
}

// Send the current segment and the next minute for smooth movement between polls.
func (r *Ride) preview(now int) Journey {
	first, last := limits(r.Calls)
	start := r.Calls[first].Dep
	for i := first + 1; i < last; i++ {
		c := r.Calls[i]
		if c.Skipped {
			continue
		}
		if c.Arr <= now {
			first = i
		}
		if c.Arr > now+60 {
			last = i
			break
		}
	}
	preview := r.section(first, last)
	preview.Start = start
	return preview
}

type Departure struct {
	ID, Line, Mode, Head string
	Dep, Delay           int
	Live                 bool
}

func departures(rides []*Ride, station, from, to, limit int) []Departure {
	result := []Departure{}
	for _, r := range rides {
		_, last := limits(r.Calls)
		for i, c := range r.Calls[:last] {
			if c.Station == station && !c.Skipped && !c.NoBoard && c.Dep >= from && c.Dep <= to {
				result = append(result, Departure{r.ID, r.Line, r.Mode, r.Head, c.Dep, c.Dep - r.Start - int(r.Trip.times[i].dep), c.Live})
			}
		}
	}
	slices.SortFunc(result, func(a, b Departure) int { return a.Dep - b.Dep })
	return result[:min(len(result), limit)]
}

type TravelLeg struct {
	From, To, Dep, Arr int
	Lines              *Journey
}

func journeys(net *mapView, from, to, depart int) [][]TravelLeg {
	// ICE can connect two local endpoints even when neither is an ICE station.
	hours := 4
	// Allow time for onward local connections on longer ICE journeys.
	if meters(net.stations[from].Point, net.stations[to].Point) > 300000 {
		hours = 8
	}
	rides := net.window(depart, depart+hours*3600)
	results := [][]TravelLeg{}
	for _, itinerary := range plan(net.stations, rides, from, to, depart) {
		var parts []TravelLeg
		for _, leg := range itinerary {
			l := TravelLeg{From: leg.From, To: leg.To, Dep: leg.Dep, Arr: leg.Arr}
			if r := leg.Ride; r != nil {
				journey := r.section(leg.From, leg.To)
				l.Lines = &journey
				l.From = r.Calls[leg.From].Station
				l.To = r.Calls[leg.To].Station
			}
			parts = append(parts, l)
		}
		if len(parts) > 0 {
			results = append(results, parts)
		}
	}
	return results
}

func validIndex(value string, n int) int {
	i, err := strconv.Atoi(value)
	if err != nil || i < 0 || i >= n {
		return -1
	}
	return i
}

func (cities Cities) api(w http.ResponseWriter, req *http.Request) {
	lastRequest.Store(time.Now().Unix())
	w.Header().Set("Cache-Control", "no-store")
	q := req.URL.Query()
	key := q.Get("city")
	if key == "" {
		key = "berlin"
	}
	if key != "all" && cities[key] == nil {
		http.Error(w, "Unbekannte Stadt", http.StatusBadRequest)
		return
	}
	net := cities.snapshot(key)
	if len(net.regions) == 0 {
		http.Error(w, "Fahrplan wird geladen", 503)
		return
	}
	if version := q.Get("version"); version != "" && version != net.version {
		http.Error(w, "Fahrplan wurde aktualisiert", http.StatusConflict)
		return
	}
	now := int(time.Now().Unix())
	var output any
	switch req.URL.Path {
	case "/api/stations":
		// A stop's geographic location can differ from its timetable network.
		// Annotate only this response, keeping the shared network unchanged.
		for i, s := range net.stations {
			switch s.Region {
			case "bremen", "hamburg", "ice":
				net.stations[i].InLowerSaxony = inLowerSaxony(s.Point)
			}
		}
		output = map[string]any{"Stations": net.stations, "Version": net.version}
	case "/api/live":
		vehicles := []Journey{}
		for _, r := range net.window(now, now+60) {
			vehicles = append(vehicles, r.preview(now))
		}
		output = map[string]any{"Time": now, "Updated": net.updated, "Feeds": net.feeds, "Vehicles": vehicles, "Version": net.version}
	case "/api/ride":
		journey := net.ride(q.Get("id"))
		if journey == nil {
			http.Error(w, "Fahrt entfällt oder ist nicht verfügbar.", 404)
			return
		}
		output = journey
	case "/api/departures":
		id := validIndex(q.Get("station"), len(net.stations))
		if id < 0 {
			http.Error(w, "Haltestelle fehlt", 400)
			return
		}
		output = net.departureBoard(id, now, q.Get("mode") == "ice", q.Get("later") == "1")
	case "/api/plan":
		from := validIndex(q.Get("from"), len(net.stations))
		to := validIndex(q.Get("to"), len(net.stations))
		depart := now
		if at := q.Get("at"); at != "" {
			d, err := time.ParseInLocation("2006-01-02T15:04", at, berlin)
			if err != nil {
				http.Error(w, "Ungültige Abfahrtszeit", 400)
				return
			}
			depart = int(d.Unix())
		}
		if from < 0 || to < 0 || from == to {
			http.Error(w, "Start und Ziel prüfen", 400)
			return
		}
		output = journeys(net, from, to, depart)
	default:
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var encoder *json.Encoder
	if strings.Contains(req.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		writer, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		defer writer.Close()
		encoder = json.NewEncoder(writer)
	} else {
		encoder = json.NewEncoder(w)
	}
	if err := encoder.Encode(output); err != nil {
		log.Print(fmt.Errorf("Antwort: %w", err))
	}
}
