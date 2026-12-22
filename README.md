# Takt Berlin

An interactive public transport map and journey planner for Berlin. Follow buses, trams, U-Bahn, S-Bahn and regional trains on routes with at least one stop in Berlin. Switch between German and English using the language button.

## Run locally

Install Go 1.26.4 or newer and run the following commands in the repository folder.

```sh
go build -o takt-berlin .
./takt-berlin
```

On Windows, run `go build -o TaktBerlin.exe .` and double-click `TaktBerlin.exe`. The app opens [the local map](http://127.0.0.1:8765/) in your browser. On other platforms, open the link manually.

The first launch downloads the VBB timetable into a local `data` folder next to the executable. Allow a moment for the timetable to load. Map tiles and real-time updates require internet access. No API key is required.

## Explore the network

- Search by line or stop and filter the map by transport mode.
- Select a vehicle to isolate its route, stops, predicted times and delays.
- Select a stop to see departures or use it as the start or end of a journey.
- Choose **Plan a route** to compare connections with up to three transfers. Short walks use straight-line distance estimates.

## How positions are estimated

Takt Berlin interpolates along the route between the previous departure and the next arrival. Filled markers use real-time predictions and outlined markers use scheduled times. Reported cancellations and skipped stops are excluded. Positions can differ from actual vehicle locations, especially during disruptions.

## Data and credits

Timetables and real-time updates from [Verkehrsverbund Berlin-Brandenburg GmbH (VBB)](https://unternehmen.vbb.de/digitale-services/datensaetze) are adapted under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). See [VBB GTFS Realtime](https://production.gtfsrt.vbb.de/) for feed availability.

Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Tiles and styles by [OpenFreeMap](https://openfreemap.org/) and [OpenMapTiles](https://openmaptiles.org/). Bundled licenses cover [MapLibre GL JS](web/MapLibre-LICENSE.txt), [Leaflet](web/Leaflet-LICENSE.txt) and [DM Sans](web/DM-Sans-LICENSE.txt).

