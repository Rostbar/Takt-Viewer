package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// localTimetable caches a selection of operators and reuses it on network
// failure. The GTFS.DE feed usually spans several daily timetable refreshes.
func localTimetable(dir string) (string, error) {
	path := filepath.Join(dir, "local-nv-v3.zip")
	modified := ""
	cached := false
	if file, err := zip.OpenReader(path); err == nil {
		cached = true
		modified = file.Comment
		file.Close()
		if stat, err := os.Stat(path); err == nil && stat.ModTime().In(berlin).Format("20060102") == time.Now().In(berlin).Format("20060102") {
			return path, nil
		}
	}
	if err := refreshLocal(path, modified); err != nil {
		if !cached {
			return "", err
		}
		log.Println("Echtzeit-Zuordnung aus lokalem Fahrplan:", err)
	}
	return path, nil
}

func refreshLocal(path, modified string) error {
	req, err := http.NewRequest(http.MethodGet, "https://download.gtfs.de/germany/nv_free/latest.zip", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", agentName)
	if _, err := http.ParseTime(modified); err == nil {
		req.Header.Set("If-Modified-Since", modified)
	}
	client := http.Client{Timeout: 5 * time.Minute}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified && modified != "" {
		now := time.Now()
		return os.Chtimes(path, now, now)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GTFS.DE Nahverkehr: %s", res.Status)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "takt-nv-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	log.Println("Lade GTFS.DE Nahverkehr für Hamburg, Köln, München und Dortmund …")
	const maxSize = 450 << 20
	n, err := io.Copy(tmp, io.LimitReader(res.Body, maxSize+1))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxSize {
		return fmt.Errorf("GTFS.DE Nahverkehr zu groß")
	}
	if last, err := http.ParseTime(res.Header.Get("Last-Modified")); err == nil {
		if err := os.Chtimes(tmp.Name(), last, last); err != nil {
			return err
		}
	}
	return compactLocal(tmp.Name(), path)
}

// Compact the GTFS.DE national local transport feed before keeping it on disk.
// Preserve its modification timestamp separately from our daily cache check.
func compactLocal(source, target string) error {
	in, err := zip.OpenReader(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	files := archive{}
	for _, f := range in.File {
		files[f.Name] = f
	}

	temp, err := os.CreateTemp(filepath.Dir(target), "takt-city-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	out := zip.NewWriter(temp)
	if err = out.SetComment(info.ModTime().UTC().Format(http.TimeFormat)); err != nil {
		return err
	}
	if err = writeLocalSubset(files, out); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}

func writeLocalSubset(a archive, out *zip.Writer) error {
	// Parse calendars before replacing a usable cache, since zip.Writer.Copy
	// preserves compressed bytes without verifying their checksum.
	if _, err := a.services(); err != nil {
		return err
	}
	for _, name := range []string{"calendar", "calendar_dates", "feed_info", "attributions"} {
		src := a[name+".txt"]
		if src != nil {
			if err := out.Copy(src); err != nil {
				return err
			}
		}
	}
	filter := func(name, fields string, keep func([]string) bool) error {
		dest, err := out.Create(name + ".txt")
		if err != nil {
			return err
		}
		w := csv.NewWriter(dest)
		if err = w.Write(strings.Fields(fields)); err != nil {
			return err
		}
		rows := 0
		err = a.read(name, fields, func(r []string) {
			if keep(r) {
				rows++
				w.Write(r)
			}
		})
		if err != nil {
			return err
		}
		if rows == 0 {
			return fmt.Errorf("keine Nahverkehrs-Daten in %s.txt", name)
		}
		w.Flush()
		return w.Error()
	}
	agencies, routes, trips := map[string]bool{}, map[string]bool{}, map[string]bool{}
	if err := filter("agency", "agency_id agency_name agency_url agency_timezone agency_lang", func(r []string) bool {
		switch r[1] {
		case "Hamburger Verkehrsverbund", "Verkehrsverbund Rhein-Sieg", "Stadtwerke München", "Münchner Verkehrs- und Tarifverbund", "Regionalverkehr Oberbayern",
			"Dortmunder Stadtwerke DSW", "Bochum-Gelsenkirchener Straßenbahnen AG", "Hagener Straßenbahn AG",
			"Straßenbahn Herne – Castrop-Rauxel GmbH", "Verkehrsgesellschaft Ennepe-Ruhr mbH", "Vestische Straßenbahnen GmbH":
		default:
			return false
		}
		agencies[r[0]] = true
		return true
	}); err != nil {
		return err
	}
	if err := filter("routes", "route_id agency_id route_short_name route_type route_long_name", func(r []string) bool {
		if !agencies[r[1]] {
			return false
		}
		routes[r[0]] = true
		return true
	}); err != nil {
		return err
	}
	if err := filter("trips", "route_id service_id trip_id", func(r []string) bool {
		if !routes[r[0]] {
			return false
		}
		trips[r[2]] = true
		return true
	}); err != nil {
		return err
	}

	stops, err := filterLocalTimes(a, out, trips)
	if err != nil {
		return err
	}
	// Parents may precede their children in the source.
	err = a.read("stops", "stop_id parent_station", func(r []string) {
		if stops[r[0]] && r[1] != "" {
			stops[r[1]] = true
		}
	})
	if err != nil {
		return err
	}
	err = filter("stops", "stop_name parent_station stop_id stop_lat stop_lon location_type", func(r []string) bool {
		if !stops[r[2]] {
			return false
		}
		delete(stops, r[2])
		return true
	})
	if err != nil {
		return err
	}
	if len(stops) != 0 {
		return fmt.Errorf("fehlende Nahverkehrs-Haltestellen: %d", len(stops))
	}
	return nil
}

// The national stop_times table expands to over 1 GB. GTFS.DE emits
// unquoted alphanumeric IDs. Skip unrelated rows without allocating strings.
func filterLocalTimes(a archive, out *zip.Writer, trips map[string]bool) (map[string]bool, error) {
	f := a["stop_times.txt"]
	if f == nil {
		return nil, fmt.Errorf("stop_times.txt fehlt")
	}
	stream, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	sc := bufio.NewScanner(stream)
	if !sc.Scan() || sc.Text() != "trip_id,arrival_time,departure_time,stop_id,stop_sequence,pickup_type,drop_off_type" {
		return nil, fmt.Errorf("unbekanntes GTFS.DE-Format in stop_times.txt")
	}
	dest, err := out.Create(f.Name)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriter(dest)
	fmt.Fprintln(w, sc.Text())
	stops := map[string]bool{}
	for sc.Scan() {
		row := sc.Bytes()
		id, rest, _ := bytes.Cut(row, []byte(","))
		if !trips[string(id)] {
			continue
		}
		_, rest, _ = bytes.Cut(rest, []byte(","))
		_, rest, _ = bytes.Cut(rest, []byte(","))
		stop, _, ok := bytes.Cut(rest, []byte(","))
		if !ok || len(stop) == 0 || bytes.Count(row, []byte(",")) != 6 {
			return nil, fmt.Errorf("ungültige Nahverkehrs-Haltezeit")
		}
		if !stops[string(stop)] {
			stops[string(stop)] = true
		}
		if _, err = w.Write(row); err != nil {
			return nil, err
		}
		w.WriteByte('\n')
	}
	if err = sc.Err(); err != nil {
		return nil, err
	}
	return stops, w.Flush()
}
