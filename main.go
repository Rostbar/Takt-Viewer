package main

import (
	"embed"
	"flag"
	"fmt"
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
		if probeErr == nil && res.Header.Get("X-Takt") == "2" && !*noOpen {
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
	cities := newCities(*dir)
	mux.HandleFunc("GET /api/", cities.api)
	mux.HandleFunc("GET /takt-status", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Takt", "2") })
	log.Println("Takt läuft unter", url)
	log.Println("Dieses Fenster zum Beenden schließen.")
	if !*noOpen {
		go openPage(url)
	}
	s := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(s.Serve(server))
}
