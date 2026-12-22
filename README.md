# Takt · Berlin & Hamburg

Takt is a local public transport map and journey planner for Berlin and Hamburg. Pick a city next to the logo and switch between German and English at any time.

| City | Services on the map | Predictions |
| --- | --- | --- |
| Berlin | Buses, trams, U-Bahn, S-Bahn and regional trains | Available VBB updates |
| Hamburg | Buses including XpressBus, U-Bahn, S-Bahn, regional trains and ferries | Matching S-Bahn and regional rail updates |

The map includes complete trips with at least one stop in the selected city, even when they continue beyond the city limits.

## Run locally

Install Go 1.26.4 or newer and run the following commands in the repository folder.

```sh
go build -o takt .
./takt
```

On Windows, run `go build -o Takt.exe .` and double-click `Takt.exe`. The app opens [the local map](http://127.0.0.1:8765/) in your browser. On other platforms, open the link manually.

Open [Hamburg](http://127.0.0.1:8765/?city=hamburg) or [Berlin](http://127.0.0.1:8765/?city=berlin) directly. Takt remembers the last city in your browser. The first visit to each city downloads its timetable into the local `data` folder next to the executable. Allow a moment for the first load. Map tiles and real-time updates require internet access. No API key is required.

## Explore the network

- Search by line or stop and filter the map by transport mode.
- Select a vehicle to isolate its route, stops, predicted times and delays.
- Select a stop to see departures or use it as the start or end of a journey.
- Choose **Plan a route** to compare connections with up to three transfers. Short walks use straight-line distance estimates.

## How positions are estimated

Takt estimates positions by interpolating along the route between the previous departure and the next arrival. Filled markers use real-time predictions and outlined markers use scheduled times. Reported cancellations and skipped stops are excluded. Positions can differ from actual vehicle locations, especially during disruptions.

Hamburg uses the hvv timetable and route geometry. To translate GTFS.DE rail updates to hvv trips, Takt checks the line, service date, stop order, coordinates and scheduled times. Ambiguous matches are discarded. Buses, U-Bahn trains and ferries in Hamburg use the timetable. If the real-time feed is unavailable or more than three minutes old, the map falls back to the timetable.

## Data and credits

Timetables and real-time updates from [Verkehrsverbund Berlin-Brandenburg GmbH (VBB)](https://unternehmen.vbb.de/digitale-services/datensaetze) are adapted under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). See [VBB GTFS Realtime](https://production.gtfsrt.vbb.de/) for feed availability.

Hamburg timetable and routes adapted from [Hamburger Verkehrsverbund GmbH, via Transparenzportal Hamburg](https://suche.transparenz.hamburg.de/dataset?q=hvv+gtfs) under [dl-de/by-2-0](https://www.govdata.de/dl-de/by-2-0). Rail matching uses the [GTFS.DE regional timetable based on DELFI data](https://gtfs.de/de/feeds/de_rv/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). [GTFS.DE real-time data](https://gtfs.de/de/realtime/) is adapted to hvv trip identifiers under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Tiles and styles by [OpenFreeMap](https://openfreemap.org/) and [OpenMapTiles](https://openmaptiles.org/). Bundled licenses cover [MapLibre GL JS](web/MapLibre-LICENSE.txt), [Leaflet](web/Leaflet-LICENSE.txt) and [DM Sans](web/DM-Sans-LICENSE.txt).

