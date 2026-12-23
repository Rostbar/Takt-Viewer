package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const agentName = "Takt/3.0 (local public transport map)"
const hvvCatalog = "https://suche.transparenz.hamburg.de/api/3/action/package_search?q=title%3AFahrplandaten%20AND%20title%3AGTFS%20AND%20title%3Ahvv&rows=3&sort=metadata_modified%20desc"
const hvvFallback = "https://daten.transparenz.hamburg.de/Dataport.HmbTG.ZS.Webservice.GetRessource100/GetRessource100.svc/c603e49c-643d-41dd-94b3-4d0524b08d34/Upload__hvv_Rohdaten_GTFS_Fpl_20261222.ZIP"

func getFile(address string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agentName)
	client := http.Client{Timeout: timeout}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return res, nil
}

// Hamburg publishes each new timetable at a different URL.
func hvvURL(body io.Reader) (string, error) {
	var catalog struct {
		Result struct {
			Results []struct {
				Resources []struct{ URL string }
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&catalog); err != nil {
		return "", err
	}
	for _, dataset := range catalog.Result.Results {
		for _, file := range dataset.Resources {
			u, err := url.Parse(file.URL)
			if err == nil && u.Scheme == "https" && u.Host == "daten.transparenz.hamburg.de" && u.User == nil && strings.HasSuffix(strings.ToLower(u.Path), ".zip") {
				return file.URL, nil
			}
		}
	}
	return "", fmt.Errorf("kein hvv-Fahrplan im Transparenzportal")
}

func latestHVV() string {
	res, err := getFile(hvvCatalog, 15*time.Second)
	if err == nil {
		defer res.Body.Close()
		var address string
		address, err = hvvURL(res.Body)
		if err == nil {
			return address
		}
	}
	log.Println("hvv-Katalog nicht erreichbar, verwende festen Download:", err)
	return hvvFallback
}

type dataset[T any] struct {
	path    string
	address func() string
	parse   func(string) (*T, error)
}

// Replace a working cache only after the new archive has been parsed.
func (d dataset[T]) download() (*T, error) {
	dir := filepath.Dir(d.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	log.Printf("Lade %s …", filepath.Base(d.path))
	res, err := getFile(d.address(), 3*time.Minute)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	f, err := os.CreateTemp(dir, "takt-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, io.LimitReader(res.Body, 300<<20))
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	n, err := d.parse(f.Name())
	if err != nil {
		return nil, err
	}
	if err := os.Rename(f.Name(), d.path); err != nil {
		return nil, err
	}
	return n, nil
}

func (d dataset[T]) load() (*T, error) {
	file, err := os.Stat(d.path)
	if err == nil && file.ModTime().In(berlin).Format("20060102") == time.Now().In(berlin).Format("20060102") {
		if n, err := d.parse(d.path); err == nil {
			return n, nil
		}
	}
	n, err := d.download()
	if err == nil {
		return n, nil
	}
	log.Println("Abruf fehlgeschlagen:", err)
	return d.parse(d.path)
}
