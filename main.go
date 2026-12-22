package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

//go:embed web
var frontend embed.FS

func download(dir string) (*Network, error) {
	client := http.Client{Timeout: 3 * time.Minute}
	req, err := http.NewRequest("GET", "https://unternehmen.vbb.de/gtfs", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TaktBerlin/1.0 (local Berlin transit map)")
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VBB: %s", response.Status)
	}
	f, err := os.CreateTemp(dir, "takt-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, io.LimitReader(response.Body, 300<<20))
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	n, err := loadNetwork(f.Name())
	if err != nil {
		return nil, err
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, "vbb.zip")); err != nil {
		return nil, err
	}
	return n, nil
}

func loadData(dir string) (*Network, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "vbb.zip")
	file, err := os.Stat(path)
	fresh := err == nil && time.Since(file.ModTime()) < 24*time.Hour
	if fresh {
		if n, err := loadNetwork(path); err == nil {
			return n, nil
		}
	}
	log.Print("Lade den aktuellen VBB-Fahrplan …")
	n, err := download(dir)
	if err == nil {
		return n, nil
	}
	log.Println("Abruf fehlgeschlagen:", err)
	return loadNetwork(path)
}

func openPage(url string) {
	if runtime.GOOS == "windows" {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
			log.Println(err)
		}
	}
}

func main() {
	dev := flag.Bool("dev", false, "Webdateien aus dem Projekt laden")
	noOpen := flag.Bool("no-open", false, "Browser nicht automatisch öffnen")
	port := flag.Int("port", 8765, "Lokaler HTTP-Port")
	dir := flag.String("data", "", "Ordner für den Fahrplan")
	idle := flag.Duration("idle", 0, "Server nach dieser Zeit ohne Kartenaufruf beenden")
	flag.Parse()
	if *dir == "" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		*dir = filepath.Join(filepath.Dir(exe), "data")
		if *dev {
			*dir = "data"
		}
	}
	lastRequest.Store(time.Now().Unix())
	if *idle > 0 {
		go func() {
			for range time.Tick(time.Minute) {
				if time.Since(time.Unix(lastRequest.Load(), 0)) > *idle {
					os.Exit(0)
				}
			}
		}()
	}
	address := fmt.Sprintf("127.0.0.1:%d", *port)
	url := "http://" + address + "/"
	server, err := net.Listen("tcp", address)
	if err != nil {
		client := http.Client{Timeout: time.Second}
		res, probeErr := client.Get(url + "takt-status")
		if probeErr == nil && res.Header.Get("X-Takt") == "Berlin" && !*noOpen {
			res.Body.Close()
			openPage(url)
			return
		}
		log.Fatal(err)
	}
	files, _ := fs.Sub(frontend, "web")
	if *dev {
		files = os.DirFS("web")
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(files)))
	mux.HandleFunc("GET /api/", api)
	mux.HandleFunc("GET /takt-status", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Takt", "Berlin") })
	log.Println("Takt Berlin läuft unter", url)
	log.Println("Dieses Fenster zum Beenden schließen.")
	go func() {
		s := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		log.Fatal(s.Serve(server))
	}()
	if !*noOpen {
		openPage(url)
	}
	start := time.Now()
	for {
		n, err := loadData(*dir)
		if err == nil {
			network.Store(n)
			log.Printf("%d Haltestellen, %d Fahrtenvarianten geladen in %.1f s", len(n.stations), len(n.trips), time.Since(start).Seconds())
			break
		}
		log.Println("Fahrplan nicht verfügbar. Neuer Versuch in einer Minute.", err)
		time.Sleep(time.Minute)
	}
	runtime.GC()
	go func() {
		for range time.Tick(24 * time.Hour) {
			updated, err := download(*dir)
			if err != nil {
				log.Println("Fahrplan-Aktualisierung:", err)
				continue
			}
			network.Store(updated)
		}
	}()
	pollRealtime()
}
