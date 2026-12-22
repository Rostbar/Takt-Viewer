package main

import (
	"math"
	"sort"
)

const (
	maxPlannerBoardings    = 4
	maxPlannerAlternatives = 4
	maxPlannerSearches     = 4
	plannerWalkRadius      = 450.0
	plannerWalkSpeed       = 1.25
	plannerTransferBuffer  = 90
	plannerFirstWalkBuffer = 30
)

// For transit legs, From and To index Ride.Calls. For walking legs, they index
// the station list. Waiting between legs is implicit in the timestamps.
type Leg struct {
	Ride     *Ride
	From, To int
	Dep, Arr int
}

type plannerPath struct {
	previous *plannerPath
	leg      Leg
}

type plannerArrival struct {
	at    int
	path  *plannerPath
	valid bool
}

type walkingEdge struct {
	station int
	seconds int
}

type plannerCell struct {
	lat, lon int
}

type journeyPlanner struct {
	stations      []Station
	rides         []*Ride
	grid          map[plannerCell][]int
	walking       [][]walkingEdge
	walkingLoaded []bool
}

type plannerOption struct {
	legs               []Leg
	dep, arr           int
	boardings, walking int
}

// plan finds a handful of useful journeys, including early-arrival, later
// departures and (when available) less transfer-intensive options.
func plan(stations []Station, rides []*Ride, from, to, depart int) [][]Leg {
	if from < 0 || from >= len(stations) || to < 0 || to >= len(stations) || from == to {
		return nil
	}
	p := newJourneyPlanner(stations, rides)
	var options []plannerOption
	searchTime := depart
	for search := 0; search < maxPlannerSearches; search++ {
		found := p.search(from, to, searchTime)
		if len(found) == 0 {
			break
		}
		var nextDeparture *plannerOption
		for i := range found {
			option := found[i]
			if !plannerContainsOption(options, option) {
				options = append(options, option)
			}
			if option.boardings > 0 && (nextDeparture == nil || plannerOptionBefore(option, *nextDeparture)) {
				nextDeparture = &found[i]
			}
		}
		if nextDeparture == nil {
			break
		}
		// Exclude the first possible departure on this journey in the next
		// search, allowing later departures to produce alternative vehicles.
		searchTime = nextDeparture.dep + 1
	}
	return choosePlannerOptions(options)
}

func newJourneyPlanner(stations []Station, rides []*Ride) *journeyPlanner {
	p := &journeyPlanner{
		stations:      stations,
		rides:         rides,
		grid:          make(map[plannerCell][]int),
		walking:       make([][]walkingEdge, len(stations)),
		walkingLoaded: make([]bool, len(stations)),
	}
	for i, station := range stations {
		if plannerHasPoint(station.Point) {
			cell := plannerCellAt(station.Point)
			p.grid[cell] = append(p.grid[cell], i)
		}
	}
	return p
}

func plannerHasPoint(point Point) bool {
	return point != (Point{}) && !math.IsNaN(point[0]) && !math.IsNaN(point[1]) &&
		math.Abs(point[0]) <= 90 && math.Abs(point[1]) <= 180
}

func plannerCellAt(point Point) plannerCell {
	// Around Berlin a 0.01 degree cell is at least 650 metres wide.
	return plannerCell{lat: int(math.Floor(point[0] * 100)), lon: int(math.Floor(point[1] * 100))}
}

func (p *journeyPlanner) nearby(station int) []walkingEdge {
	if p.walkingLoaded[station] {
		return p.walking[station]
	}
	p.walkingLoaded[station] = true
	point := p.stations[station].Point
	if !plannerHasPoint(point) {
		return nil
	}
	cell := plannerCellAt(point)
	for lat := cell.lat - 1; lat <= cell.lat+1; lat++ {
		for lon := cell.lon - 1; lon <= cell.lon+1; lon++ {
			for _, neighbor := range p.grid[plannerCell{lat: lat, lon: lon}] {
				if neighbor == station {
					continue
				}
				distance := meters(point, p.stations[neighbor].Point)
				if distance > plannerWalkRadius {
					continue
				}
				seconds := max(30, int(math.Ceil(distance/plannerWalkSpeed)))
				p.walking[station] = append(p.walking[station], walkingEdge{station: neighbor, seconds: seconds})
			}
		}
	}
	return p.walking[station]
}

func (p *journeyPlanner) withWalking(direct []plannerArrival) []plannerArrival {
	arrivals := append([]plannerArrival(nil), direct...)
	for from, arrival := range direct {
		if !arrival.valid {
			continue
		}
		// One short walk between transit legs is allowed. Only expand the
		// original arrivals so adjacent footpaths do not chain indefinitely.
		for _, edge := range p.nearby(from) {
			at := arrival.at + edge.seconds
			if arrivals[edge.station].valid && arrivals[edge.station].at <= at {
				continue
			}
			arrivals[edge.station] = plannerArrival{
				at:    at,
				path:  &plannerPath{previous: arrival.path, leg: Leg{From: from, To: edge.station, Dep: arrival.at, Arr: at}},
				valid: true,
			}
		}
	}
	return arrivals
}

func (p *journeyPlanner) search(from, to, depart int) []plannerOption {
	direct := make([]plannerArrival, len(p.stations))
	direct[from] = plannerArrival{at: depart, valid: true}
	previous := p.withWalking(direct)
	best := append([]plannerArrival(nil), previous...)
	var options []plannerOption
	if previous[to].valid {
		options = append(options, plannerPathOption(previous[to].path))
	}
	for round := 1; round <= maxPlannerBoardings; round++ {
		direct := p.boardRides(previous, round, depart)
		next := p.withWalking(direct)
		improved := false
		for station, arrival := range next {
			if !arrival.valid {
				continue
			}
			if best[station].valid && best[station].at <= arrival.at {
				// With fewer boardings the same or earlier arrival was already
				// reachable, including any onward connections from it.
				next[station] = plannerArrival{}
				continue
			}
			best[station] = arrival
			improved = true
		}
		if !improved {
			break
		}
		if next[to].valid {
			options = append(options, plannerPathOption(next[to].path))
		}
		previous = next
	}
	return options
}

func (p *journeyPlanner) boardRides(previous []plannerArrival, round, depart int) []plannerArrival {
	arrivals := make([]plannerArrival, len(p.stations))
	for _, ride := range p.rides {
		if ride == nil || len(ride.Calls) < 2 || ride.Calls[len(ride.Calls)-1].Arr < depart {
			continue
		}
		boarded := -1
		var parent *plannerPath
		for i, call := range ride.Calls {
			station := call.Station
			if call.Skipped || station < 0 || station >= len(p.stations) {
				continue
			}
			if boarded >= 0 {
				board := ride.Calls[boarded]
				if call.NoAlight || call.Arr < board.Dep || (arrivals[station].valid && arrivals[station].at <= call.Arr) {
					continue
				}
				arrivals[station] = plannerArrival{
					at:    call.Arr,
					path:  &plannerPath{previous: parent, leg: Leg{Ride: ride, From: boarded, To: i, Dep: board.Dep, Arr: call.Arr}},
					valid: true,
				}
				continue
			}
			arrival := previous[station]
			if call.NoBoard || !arrival.valid {
				continue
			}
			buffer := plannerTransferBuffer
			if round == 1 {
				buffer = 0
				if arrival.path != nil {
					buffer = plannerFirstWalkBuffer
				}
			}
			if arrival.at+buffer <= call.Dep {
				boarded = i
				parent = arrival.path
			}
		}
	}
	return arrivals
}

func plannerPathOption(path *plannerPath) plannerOption {
	var legs []Leg
	for node := path; node != nil; node = node.previous {
		legs = append(legs, node.leg)
	}
	for i, j := 0, len(legs)-1; i < j; i, j = i+1, j-1 {
		legs[i], legs[j] = legs[j], legs[i]
	}
	if len(legs) > 1 && legs[0].Ride == nil {
		// Leave the origin later if it avoids waiting at the initial stop.
		duration := legs[0].Arr - legs[0].Dep
		legs[0].Arr = legs[1].Dep - plannerFirstWalkBuffer
		legs[0].Dep = legs[0].Arr - duration
	}
	option := plannerOption{legs: legs, dep: legs[0].Dep, arr: legs[len(legs)-1].Arr}
	for _, leg := range legs {
		if leg.Ride != nil {
			option.boardings++
		} else {
			option.walking += leg.Arr - leg.Dep
		}
	}
	return option
}

func plannerContainsOption(options []plannerOption, option plannerOption) bool {
	for _, other := range options {
		if len(option.legs) != len(other.legs) {
			continue
		}
		same := true
		for i, leg := range option.legs {
			compare := other.legs[i]
			if leg.Ride != compare.Ride || leg.From != compare.From || leg.To != compare.To {
				same = false
				break
			}
		}
		if same {
			return true
		}
	}
	return false
}

func plannerOptionBefore(a, b plannerOption) bool {
	if a.arr != b.arr {
		return a.arr < b.arr
	}
	if a.boardings != b.boardings {
		return a.boardings < b.boardings
	}
	if a.walking != b.walking {
		return a.walking < b.walking
	}
	return a.dep > b.dep
}

func plannerDominates(a, b plannerOption) bool {
	return a.dep >= b.dep && a.arr <= b.arr && a.boardings <= b.boardings && a.walking <= b.walking &&
		(a.dep > b.dep || a.arr < b.arr || a.boardings < b.boardings || a.walking < b.walking)
}

func choosePlannerOptions(options []plannerOption) [][]Leg {
	if len(options) == 0 {
		return nil
	}
	sort.SliceStable(options, func(i, j int) bool { return plannerOptionBefore(options[i], options[j]) })
	var useful []plannerOption
	for i, option := range options {
		dominated := false
		for j, other := range options {
			if i != j && plannerDominates(other, option) {
				dominated = true
				break
			}
		}
		if !dominated {
			useful = append(useful, option)
		}
	}
	chosen := []plannerOption{useful[0]}
	// Keep room for a simpler journey if it adds at most 30 minutes to
	// the arrival time compared with the fastest option.
	simplest := useful[0]
	for _, option := range useful[1:] {
		if option.arr-useful[0].arr > 30*60 {
			break
		}
		if option.boardings < simplest.boardings {
			simplest = option
		}
	}
	if simplest.boardings < chosen[0].boardings {
		chosen = append(chosen, simplest)
	}
	for _, option := range useful[1:] {
		if len(chosen) == maxPlannerAlternatives {
			break
		}
		if !plannerContainsOption(chosen, option) {
			chosen = append(chosen, option)
		}
	}
	sort.SliceStable(chosen, func(i, j int) bool { return plannerOptionBefore(chosen[i], chosen[j]) })
	result := make([][]Leg, 0, len(chosen))
	for _, option := range chosen {
		result = append(result, option.legs)
	}
	return result
}
