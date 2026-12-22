package main

import "math"

const earthRadiusMeters = 6371008.8
const radiansPerDegree = math.Pi / 180

func meters(a, b Point) float64 {
	latA := a[0] * radiansPerDegree
	latB := b[0] * radiansPerDegree
	dLat := (latB - latA) / 2
	dLon := (b[1] - a[1]) * radiansPerDegree / 2
	h := math.Pow(math.Sin(dLat), 2) + math.Cos(latA)*math.Cos(latB)*math.Pow(math.Sin(dLon), 2)
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(math.Min(1, h)))
}

// localShape represents the shape in a planar coordinate system measured in
// meters, sufficiently accurate for projecting stops onto segments in Berlin.
type localShape struct {
	points      []Point
	distances   []float64
	origin      Point
	lonScale    float64
	totalLength float64
}

func (s localShape) project(p Point) Point {
	latScale := earthRadiusMeters * radiansPerDegree
	return Point{
		(p[0] - s.origin[0]) * latScale,
		(p[1] - s.origin[1]) * s.lonScale,
	}
}

func makeLocalShape(shape []Point) localShape {
	s := localShape{
		points:    make([]Point, len(shape)),
		distances: make([]float64, len(shape)),
		origin:    shape[0],
		lonScale:  earthRadiusMeters * radiansPerDegree * math.Cos(shape[0][0]*radiansPerDegree),
	}
	for i, point := range shape {
		s.points[i] = s.project(point)
		if i > 0 {
			previous := s.points[i-1]
			current := s.points[i]
			s.totalLength += math.Hypot(current[0]-previous[0], current[1]-previous[1])
		}
		s.distances[i] = s.totalLength
	}
	return s
}

// Each stop can match any shape vertex (even index) or its nearest projection
// onto any segment (odd index). Positions are ordered along the shape.
type shapeCandidate struct {
	position float64
	distance float64
	errorSq  float64
}

func (s localShape) candidate(stop Point, index int) shapeCandidate {
	vertex := index / 2
	a := s.points[vertex]
	dLat, dLon := stop[0]-a[0], stop[1]-a[1]
	candidate := shapeCandidate{
		position: float64(vertex),
		distance: s.distances[vertex],
		errorSq:  dLat*dLat + dLon*dLon,
	}
	if index%2 == 0 {
		return candidate
	}

	b := s.points[vertex+1]
	vLat, vLon := b[0]-a[0], b[1]-a[1]
	lengthSq := vLat*vLat + vLon*vLon
	if lengthSq == 0 {
		return candidate
	}
	fraction := (dLat*vLat + dLon*vLon) / lengthSq
	fraction = math.Max(0, math.Min(1, fraction))
	dLat -= fraction * vLat
	dLon -= fraction * vLon
	candidate.position += fraction
	candidate.distance += fraction * (s.distances[vertex+1] - s.distances[vertex])
	candidate.errorSq = dLat*dLat + dLon*dLon
	return candidate
}

// matchShape finds a monotonic sequence of projections for the ordered stops.
// Matching globally handles loops and shared tracks that pass a stop multiple
// times. Including vertices permits a vehicle to remain at the same position.
func matchShape(shape, stops []Point) ([]Point, []int) {
	if len(stops) == 0 {
		return append([]Point(nil), shape...), nil
	}
	fallback := func() ([]Point, []int) {
		indexes := make([]int, len(stops))
		for i := range indexes {
			indexes[i] = i
		}
		return append([]Point(nil), stops...), indexes
	}
	if len(shape) < 2 {
		return fallback()
	}

	s := makeLocalShape(shape)
	if s.totalLength == 0 || math.IsNaN(s.totalLength) || math.IsInf(s.totalLength, 0) {
		return fallback()
	}
	count := len(shape)*2 - 1
	previousPositions := make([]float64, count)
	currentPositions := make([]float64, count)
	previousCosts := make([]float64, count)
	currentCosts := make([]float64, count)
	predecessors := make([]int32, len(stops)*count)

	// If shape endpoints and trip endpoints are close, prefer the full path
	// when there is more than one equally good projection on a loop.
	anchorEndpoints := len(stops) > 1 &&
		meters(shape[0], stops[0]) <= 50 &&
		meters(shape[len(shape)-1], stops[len(stops)-1]) <= 50
	const endpointBias = 0.001

	for i, stop := range stops {
		localStop := s.project(stop)
		bestCost := math.Inf(1)
		bestIndex := -1
		previousIndex := 0
		for j := 0; j < count; j++ {
			candidate := s.candidate(localStop, j)
			currentPositions[j] = candidate.position
			cost := candidate.errorSq

			if i == 0 {
				if anchorEndpoints {
					cost += endpointBias * candidate.distance
				}
				currentCosts[j] = cost
				continue
			}

			// A running minimum keeps the search linear in the shape length.
			for previousIndex < count && previousPositions[previousIndex] <= candidate.position {
				if previousCosts[previousIndex] < bestCost {
					bestCost = previousCosts[previousIndex]
					bestIndex = previousIndex
				}
				previousIndex++
			}
			currentCosts[j] = cost + bestCost
			predecessors[i*count+j] = int32(bestIndex)
			if i == len(stops)-1 && anchorEndpoints {
				currentCosts[j] += endpointBias * (s.totalLength - candidate.distance)
			}
		}
		previousPositions, currentPositions = currentPositions, previousPositions
		previousCosts, currentCosts = currentCosts, previousCosts
	}

	matchIndex := -1
	matchCost := math.Inf(1)
	for j, cost := range previousCosts {
		if cost < matchCost {
			matchIndex, matchCost = j, cost
		}
	}
	if matchIndex == -1 {
		return fallback()
	}

	positions := make([]float64, len(stops))
	for i := len(stops) - 1; i >= 0; i-- {
		candidate := s.candidate(s.project(stops[i]), matchIndex)
		// Inconsistent shape data is unsuitable for vehicle interpolation.
		const maxStopDistanceMeters = 500
		if candidate.errorSq > maxStopDistanceMeters*maxStopDistanceMeters ||
			math.IsNaN(candidate.errorSq) {
			return fallback()
		}
		positions[i] = candidate.position
		if i > 0 {
			matchIndex = int(predecessors[i*count+matchIndex])
			if matchIndex < 0 {
				return fallback()
			}
		}
	}

	// Add projections between existing vertices. Duplicate points at shared
	// positions keep stop indexes strictly increasing, even at repeated stops.
	result := make([]Point, 0, len(shape)+len(stops))
	indexes := make([]int, len(stops))
	nextVertex := 0
	for i, position := range positions {
		vertex := int(position)
		for nextVertex <= vertex {
			result = append(result, shape[nextVertex])
			nextVertex++
		}
		fraction := position - float64(vertex)
		point := shape[vertex]
		if fraction > 0 {
			next := shape[vertex+1]
			point = Point{
				point[0] + fraction*(next[0]-point[0]),
				point[1] + fraction*(next[1]-point[1]),
			}
		}
		index := len(result) - 1
		if fraction > 0 || (i > 0 && indexes[i-1] == index) {
			result = append(result, point)
			index = len(result) - 1
		}
		indexes[i] = index
	}
	result = append(result, shape[nextVertex:]...)
	return result, indexes
}
