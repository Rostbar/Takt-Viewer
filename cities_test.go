package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCityQueries(t *testing.T) {
	cities := newCities(t.TempDir())
	now := time.Now().Unix()
	for key, c := range cities {
		c.start.Do(func() {}) // supply a local snapshot without starting downloads
		n := &Network{version: key, stations: []Station{{Name: c.name}}}
		if key == "hamburg" {
			n.realtime.Store(&Realtime{Timestamp: now})
		} else {
			n.realtime.Store(&Realtime{Timestamp: now - 181})
		}
		c.network.Store(n)
	}
	for _, tc := range []struct {
		query, city string
		stamp       int64
	}{
		{"?city=hamburg", "hamburg", now},
		{"", "berlin", 0},
		{"?city=berlin", "berlin", 0},
		{"?city=muenchen", "muenchen", 0},
		{"?city=dortmund", "dortmund", 0},
		{"?city=hamburg", "hamburg", now},
	} {
		for _, path := range []string{"stations", "live"} {
			rec := httptest.NewRecorder()
			cities.api(rec, httptest.NewRequest(http.MethodGet, "/api/"+path+tc.query, nil))
			var data struct {
				Version  string
				Updated  int64
				Stations []Station
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil || data.Version != tc.city {
				t.Fatalf("unexpected response for %s%s: %s", path, tc.query, rec.Body)
			}
			if path == "live" && data.Updated != tc.stamp {
				t.Errorf("wrong feed for %s: %d", tc.city, data.Updated)
			}
			if path == "stations" && (len(data.Stations) != 1 || data.Stations[0].Name != cities[tc.city].name) {
				t.Errorf("wrong stations for %s", tc.city)
			}
		}
	}
	rec := httptest.NewRecorder()
	cities.api(rec, httptest.NewRequest(http.MethodGet, "/api/stations?city=other", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatal("unrecognized city should be rejected")
	}
}

func TestHVVCatalog(t *testing.T) {
	const schedule = "https://daten.transparenz.hamburg.de/example.ZIP"
	const catalog = `{"result":{"results":[
  {"resources":[{"url":"https://other.example/example.zip"},{"url":"https://daten.transparenz.hamburg.de/notes.pdf"}]},
  {"resources":[{"url":"` + schedule + `"}]}
 ]}}`
	if result, err := hvvURL(strings.NewReader(catalog)); err != nil || result != schedule {
		t.Fatalf("unexpected result %q, %v", result, err)
	}
	if _, err := hvvURL(strings.NewReader("{}")); err == nil {
		t.Fatal("empty catalog accepted")
	}
}
