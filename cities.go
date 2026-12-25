package main

import (
	"log"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type City struct {
	name      string
	schedule  dataset[Network]
	rail      *railSource
	isBremen  bool
	isHamburg bool
	isICE     bool
	local     *localSource
	feedURL   string

	start       sync.Once
	network     atomic.Pointer[Network]
	lastRequest atomic.Int64
}

type Cities map[string]*City

func newCities(dir string) Cities {
	rail := &railSource{file: dataset[RailIndex]{filepath.Join(dir, "rv.zip"), func() string { return "https://download.gtfs.de/germany/rv_free/latest.zip" }, loadRail}}
	schedule := func(file, prefix string, address func() string) dataset[Network] {
		return dataset[Network]{filepath.Join(dir, file), address, func(path string) (*Network, error) {
			if prefix == "VBN" {
				index, err := rail.index()
				if err != nil {
					log.Println("Bremen Regionalverkehr:", err)
				}
				return loadNetwork(path, prefix, index)
			}
			return loadNetwork(path, prefix, nil)
		}}
	}
	local := &localSource{dir: dir}
	cities := Cities{
		"ice": {
			name: "ICE", isICE: true, rail: rail,
			schedule: dataset[Network]{filepath.Join(dir, "fv.zip"), func() string { return "https://download.gtfs.de/germany/fv_free/latest.zip" }, loadICE},
		},
		"dortmund": {
			name: "Dortmund", local: local, rail: rail,
			schedule: schedule("vrr.zip", dortmundPrefix, latestVRR),
		},
		"muenchen": {
			name: "München", local: local, rail: rail,
			schedule: schedule("mvv.zip", munichPrefix, func() string {
				return "https://www.mvv-muenchen.de/fileadmin/mediapool/developer/opendata/gesamt_gtfs.zip"
			}),
		},
		"koeln": {
			name: "Köln", local: local, rail: rail,
			schedule: schedule("vrs.zip", colognePrefix, func() string { return "https://download.vrs.de/gtfs/google_transit_goR.zip" }),
		},
		"berlin": {
			name:     "Berlin",
			schedule: schedule("vbb.zip", "de:11000:", func() string { return "https://unternehmen.vbb.de/gtfs" }),
			feedURL:  "https://production.gtfsrt.vbb.de/data",
		},
		"hamburg": {
			name: "Hamburg", isHamburg: true, local: local,
			schedule: schedule("hvv.zip", "de:02000:", latestHVV),
			rail:     rail,
		},
		"bremen": {
			name: "Bremen", isBremen: true,
			schedule: schedule("vbn.zip", "VBN", func() string { return "https://api.transitous.org/gtfs/de_VBN.gtfs.zip" }),
			feedURL:  "https://gtfsr.vbn.de/gtfsr_connect.bin",
			rail:     rail,
		},
	}
	// Both regions are published together from one Connect archive.
	cities["niedersachsen"] = cities["bremen"]
	return cities
}

// On phones only one compressed timetable is expanded at a time.
var loads = make(chan struct{}, 3)
var pausePredictions atomic.Bool
var skipLocalPredictions atomic.Bool

func (c *City) load(refresh bool) (*Network, error) {
	loads <- struct{}{}
	defer func() { <-loads }()
	if refresh {
		return c.schedule.download()
	}
	return c.schedule.load()
}

// Each network loads and refreshes independently.
func (c *City) run() {
	for {
		n, err := c.load(false)
		if err == nil {
			c.network.Store(n)
			log.Printf("%s: %d Haltestellen, %d Fahrtenvarianten", c.name, len(n.stations), len(n.trips))
			if state := n.lowerSaxony; state != nil {
				log.Printf("Niedersachsen: %d Haltestellen, %d Fahrtenvarianten", len(state.stations), len(state.trips))
			}
			break
		}
		log.Println(c.name, "Fahrplan nicht verfügbar. Neuer Versuch in einer Minute.", err)
		time.Sleep(time.Minute)
	}
	if c.local != nil {
		go c.pollLocal()
	}
	if c.feedURL != "" {
		go c.pollRealtime()
	}
	if c.rail != nil {
		go c.pollRail()
	}
	runtime.GC()
	for range time.Tick(24 * time.Hour) {
		updated, err := c.load(true)
		if err != nil {
			log.Println(c.name, "Fahrplan-Aktualisierung:", err)
			continue
		}
		c.network.Store(updated)
	}
}

func (c *City) activeNetwork() *Network {
	for pausePredictions.Load() || time.Now().Unix()-c.lastRequest.Load() > 120 {
		time.Sleep(3 * time.Second)
	}
	return c.network.Load()
}

func (c *City) pollRealtime() {
	var previous *Network
	var tag string
	interval := 25 * time.Second
	if c.isBremen {
		interval = time.Minute
	}
	for {
		n := c.activeNetwork()
		if n != previous {
			tag, previous = "", n
		}
		data, next, err := fetchRealtime(c.feedURL, tag)
		if err != nil {
			log.Println(c.name, "Echtzeit:", err)
		} else if data != nil {
			if c.isBremen {
				if state := n.lowerSaxony; state != nil {
					state.realtime.Store(state.matchVBN(data))
				}
				data = n.matchVBN(data)
			}
			n.realtime.Store(data)
			tag = next
		}
		time.Sleep(interval)
	}
}

// Share the national feed between ICE and the participating cities. Keep the
// static index used for Bremen IDs tied to that network's release.
type railSource struct {
	file     dataset[RailIndex]
	indexMu  sync.Mutex
	loaded   time.Time
	cache    *RailIndex
	feedMu   sync.Mutex
	polled   time.Time
	tag      string
	realtime *Realtime
}

func (s *railSource) index() (*RailIndex, error) {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.cache == nil || time.Since(s.loaded) >= 24*time.Hour {
		data, err := s.file.load()
		if err != nil {
			return s.cache, err
		}
		s.cache, s.loaded = data, time.Now()
	}
	return s.cache, nil
}

func (s *railSource) latest() *Realtime {
	s.feedMu.Lock()
	defer s.feedMu.Unlock()
	if time.Since(s.polled) > 20*time.Second {
		data, tag, err := fetchRealtime("https://realtime.gtfs.de/realtime-free.pb", s.tag)
		s.polled = time.Now()
		if err != nil {
			log.Println("GTFS.DE:", err)
		} else if data != nil {
			s.realtime, s.tag = data, tag
		}
	}
	return s.realtime
}

func (c *City) pollRail() {
	for {
		n := c.activeNetwork()
		if c.isICE {
			if rt := c.rail.latest(); fresh(rt) {
				n.realtime.Store(n.iceUpdates(rt))
			}
			time.Sleep(25 * time.Second)
			continue
		}
		index := n.rail
		if !c.isBremen {
			var err error
			index, err = c.rail.index()
			if err != nil {
				log.Println(c.name, "Regionalfahrplan:", err)
			}
		}
		if index != nil {
			if rt := c.rail.latest(); fresh(rt) {
				var matched *Realtime
				switch {
				case c.isBremen:
					matched = &Realtime{Timestamp: rt.Timestamp, Updates: index.bremenUpdates(rt)}
					if state := n.lowerSaxony; state != nil {
						state.regional.Store(state.lowerRailUpdates(index, rt))
					}
				case c.isHamburg:
					matched = index.match(n, rt)
				default:
					matched = matchNational(index.cityRail, n, rt, false)
				}
				if len(matched.Updates) == 0 {
					matched = nil
				}
				n.regional.Store(matched)
			}
		}
		time.Sleep(25 * time.Second)
	}
}
