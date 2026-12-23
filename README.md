# Takt · Berlin, Hamburg, Bremen & ICE

Takt is a public transport map and journey planner that runs on your Android device or computer. It shows Berlin, Hamburg and the Bremen region together. The desktop map also covers ICE services across Germany. Click a city on the map or use the menu next to the logo to zoom in. All three networks keep updating as you move around. The app supports German and English.

| Network | Services on the map | Predictions |
| --- | --- | --- |
| Berlin | Buses, trams, U-Bahn, S-Bahn and regional trains | Available VBB updates |
| Hamburg | Buses including XpressBus, U-Bahn, S-Bahn, regional trains and ferries | Matching S-Bahn and regional rail updates |
| Bremen region | Buses, trams, Regio-S-Bahn, regional trains and ferries | Available VBN and GTFS.DE updates |
| ICE (desktop) | ICE lines in the German long-distance feed, including cross-border stops | Matching GTFS.DE rail updates |

Berlin and Hamburg include complete trips with at least one stop in the respective city. The Bremen area includes VBN services around Bremen, Oldenburg, Delmenhorst and Bremerhaven, plus regional trains serving local hubs. A vehicle can travel beyond these areas.

## Android

The previously built APK covers the three regional networks. This desktop update does not replace it.

Install the signed `Takt.apk` on a 64-bit ARM or x86 device running Android 8.0 or later with an up-to-date Android System WebView. The phone runs the map, timetable processing and route planner locally. No PC or separate server is needed.

At first launch, confirm the timetable download over Wi-Fi. Allow about 210 MB for the timetable archives, plus space for updates. The app refreshes these files daily when in use, which can download a similar amount again. The three regions load one at a time to limit peak memory use. Map tiles and predictions require internet access. Live polling pauses when the app is in the background.

### Build the APK on Windows

Install Go 1.26.4 or newer, JDK 21, Android SDK Platform 36, Build Tools 36.1.0 and Android NDK r30. Set `JAVA_HOME`, `ANDROID_SDK_ROOT` and `ANDROID_NDK_HOME` to those installations. From the repository root, run the following in PowerShell.

```powershell
.\android\build.ps1
```

The script compiles both native libraries, packages the web assets, then signs and verifies `outputs\Takt.apk`. On the first build it creates a private signing key in `$HOME\.android\takt` and stores its password using Windows DPAPI. Use the same Windows account and key directory for updates. Use `-KeyDir` to choose another private location. Keep the key and password files out of version control.

## Desktop

Install Go 1.26.4 or newer and run the following commands in the repository folder.

```sh
go build -o takt .
./takt
```

On Windows, run `go build -o Takt.exe .` and double-click `Takt.exe`. The app opens [the local map](http://127.0.0.1:8765/) in your browser. On other platforms, open the link manually.

Start with [all cities](http://127.0.0.1:8765/?city=all) or jump straight to [Berlin](http://127.0.0.1:8765/?city=berlin), [Hamburg](http://127.0.0.1:8765/?city=hamburg) or [Bremen](http://127.0.0.1:8765/?city=bremen). Choose [ICE map](http://127.0.0.1:8765/?city=ice) to see only ICE trains across Germany. Returning to a city restores your local transport filters. Takt remembers the last view in your browser.

The first visit downloads around 210 MB of compressed timetables into the local `data` folder next to the executable. Each network becomes available as it finishes loading. Allow some time and memory for processing the timetables. Map tiles, timetable refreshes and live predictions require internet access. No API key is required.

## Explore the network

- Search across all networks by line or stop. Region labels distinguish identical line numbers.
- Filter by transport mode. The city labels count local trips for each network, including trips outside the current view. ICEs have their own count across Germany. In the ICE-only view, stations served by ICE trains show ICE departures.
- Click the status indicator to see prediction coverage and data timestamps for each network.
- Select a vehicle to isolate its route, stops, predicted times and delays.
- Select a stop to see departures or use it as the start or end of a journey.
- Choose **Plan a route** to compare connections with up to three transfers. Short walks use straight-line distance estimates. The planner can find trips across networks when the available routes connect, such as Bremen to Hamburg on RE4 or RB41. The planner searches a four-hour window and includes ICE trips even if both endpoints are local stops. It can combine an S-Bahn, an ICE and another local train. Check actual transfer times and ticket requirements with the operator.

## How positions are estimated

Takt estimates positions by interpolating along the route between the previous departure and the next arrival. When route geometry is missing, Takt interpolates in a straight line between stops. Filled markers use real-time predictions and outlined markers use scheduled times. Reported cancellations and skipped stops are excluded. Positions can differ from actual vehicle locations, especially during disruptions.

ICE labels such as **ICE 28** identify lines. Several individual trains can share a label. Select a marker to see the specific trip, destination and stops. Takt validates predictions against the route, service day, trip and stop order. Without a matching update it uses scheduled times.

The free long-distance timetable omits track geometry. Takt estimates each leg using a simplified graph of OpenStreetMap railway tracks, preferring tracks tagged for the same ICE line. Dashed ICE segments mark straight-line estimates where a plausible path is missing. The graph cannot identify actual diversions or individual tracks in a station. The positions are estimates without onboard GPS.

Hamburg uses the hvv timetable and route geometry. To translate GTFS.DE rail updates to hvv trips, Takt checks the line, service date, stop order, coordinates and scheduled times. Ambiguous matches are discarded. Buses, U-Bahn trains and ferries in Hamburg use the timetable. If the real-time feed is unavailable or more than three minutes old, the map falls back to the timetable.

Bremen uses VBN trip and stop sequences to match predictions to scheduled services, including trips after midnight. Regional rail data supplements the local timetable. Services running through to Hamburg are drawn from the hvv timetable to avoid duplicate trains.

## Data and credits

Timetables and real-time updates from [Verkehrsverbund Berlin-Brandenburg GmbH (VBB)](https://unternehmen.vbb.de/digitale-services/datensaetze) are adapted under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). See [VBB GTFS Realtime](https://production.gtfsrt.vbb.de/) for feed availability.

Hamburg timetable and routes adapted from [Hamburger Verkehrsverbund GmbH, via Transparenzportal Hamburg](https://suche.transparenz.hamburg.de/dataset?q=hvv+gtfs) under [dl-de/by-2-0](https://www.govdata.de/dl-de/by-2-0). Rail matching uses the [GTFS.DE regional timetable based on DELFI data](https://gtfs.de/de/feeds/de_rv/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). [GTFS.DE real-time data](https://gtfs.de/de/realtime/) is adapted to hvv trip identifiers under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

Bremen timetable adapted from the [VBN feed distributed by Transitous](https://github.com/public-transport/transitous/blob/main/feeds/de.json) and [real-time updates from Verkehrsverbund Bremen/Niedersachsen](https://www.vbn.de/service/entwicklerinfos/open-data-und-open-service) under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). The regional rail timetable and predictions come from GTFS.DE under the licenses above.

The ICE timetable is adapted from [GTFS.DE long-distance data based on DELFI](https://gtfs.de/de/feeds/de_fv/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The same [GTFS.DE predictions](https://gtfs.de/de/realtime/) serve Hamburg, Bremen and ICE under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

The independent [track graph](tracks/ice.json.gz) is adapted from © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright) under [ODbL 1.0](https://opendatacommons.org/licenses/odbl/1-0/). It contains simplified railway segments from ICE and other long-distance route relations, including shared tracks. The graph is bundled with the executable. To regenerate it, export the two Overpass queries in [tracks/prepare.py](tracks/prepare.py) as JSON and run `python tracks/prepare.py ice.json other.json` before building.

Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Tiles and styles by [OpenFreeMap](https://openfreemap.org/) and [OpenMapTiles](https://openmaptiles.org/). Bundled licenses cover [MapLibre GL JS](web/MapLibre-LICENSE.txt), [Leaflet](web/Leaflet-LICENSE.txt) and [DM Sans](web/DM-Sans-LICENSE.txt).

