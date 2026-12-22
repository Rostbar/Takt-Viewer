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
	name     string
	schedule dataset[Network]
	rail     *dataset[RailIndex]
	feedURL  string

	start       sync.Once
	network     atomic.Pointer[Network]
	lastRequest atomic.Int64
}

type Cities map[string]*City

func newCities(dir string) Cities {
	schedule := func(file, prefix string, address func() string) dataset[Network] {
		return dataset[Network]{filepath.Join(dir, file), address, func(path string) (*Network, error) {
			return loadNetwork(path, prefix)
		}}
	}
	return Cities{
		"berlin": {
			name:     "Berlin",
			schedule: schedule("vbb.zip", "de:11000:", func() string { return "https://unternehmen.vbb.de/gtfs" }),
			feedURL:  "https://production.gtfsrt.vbb.de/data",
		},
		"hamburg": {
			name:     "Hamburg",
			schedule: schedule("hvv.zip", "de:02000:", latestHVV),
			rail:     &dataset[RailIndex]{filepath.Join(dir, "rv.zip"), func() string { return "https://download.gtfs.de/germany/rv_free/latest.zip" }, loadRail},
			feedURL:  "https://realtime.gtfs.de/realtime-free.pb",
		},
	}
}

// A city starts on first use. Multiple tabs can follow different networks.
func (c *City) run() {
	for {
		n, err := c.schedule.load()
		if err == nil {
			c.network.Store(n)
			log.Printf("%s: %d Haltestellen, %d Fahrtenvarianten", c.name, len(n.stations), len(n.trips))
			break
		}
		log.Println(c.name, "Fahrplan nicht verfügbar. Neuer Versuch in einer Minute.", err)
		time.Sleep(time.Minute)
	}
	go c.pollRealtime()
	runtime.GC()
	for range time.Tick(24 * time.Hour) {
		updated, err := c.schedule.download()
		if err != nil {
			log.Println(c.name, "Fahrplan-Aktualisierung:", err)
			continue
		}
		c.network.Store(updated)
	}
}

func (c *City) pollRealtime() {
	var previous *Network
	var rail *RailIndex
	var refreshRail time.Time
	var tag string
	for {
		if time.Now().Unix()-c.lastRequest.Load() > 120 {
			time.Sleep(3 * time.Second)
			continue
		}
		n := c.network.Load()
		if n != previous {
			tag, previous = "", n
		}
		if c.rail != nil && time.Now().After(refreshRail) {
			next, err := c.rail.load()
			if err != nil {
				log.Println(c.name, "Bahnfahrplan:", err)
				refreshRail = time.Now().Add(5 * time.Minute)
			} else {
				rail, tag = next, ""
				refreshRail = time.Now().Add(24 * time.Hour)
			}
		}
		if c.rail != nil && rail == nil {
			time.Sleep(30 * time.Second)
			continue
		}
		data, next, err := fetchRealtime(c.feedURL, tag)
		if err != nil {
			log.Println(c.name, "Echtzeit:", err)
		} else if data != nil {
			if rail != nil {
				data = rail.match(n, data)
				if len(data.Updates) == 0 {
					data = nil
				}
			}
			n.realtime.Store(data)
			tag = next
		}
		time.Sleep(25 * time.Second)
	}
}
