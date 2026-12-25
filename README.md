# Takt · Berlin, Hamburg, Bremen, Lower Saxony, Cologne, Dortmund, Munich & ICE

Takt is a public transport map and journey planner that runs on your Android device or computer. The map shows Berlin, Hamburg, Bremen, Lower Saxony, Cologne, Dortmund and Munich together with ICE services across Germany. Click a city on the map or use the menu next to the logo to zoom in. All networks keep updating as you move around. The app supports German and English.

| Network | Services on the map | Predictions |
| --- | --- | --- |
| Berlin | Buses, trams, U-Bahn, S-Bahn and regional trains | Available VBB updates |
| Hamburg | Buses including XpressBus, U-Bahn, S-Bahn, regional trains and ferries | Matching GTFS.DE updates for rail, buses, U-Bahn and ferries |
| Bremen region | Buses, trams, Regio-S-Bahn, regional trains and ferries | Available VBN and GTFS.DE updates |
| Lower Saxony | Buses, Hanover light rail, Brunswick trams, S-Bahn and regional trains | Available Connect and GTFS.DE updates |
| Cologne | Buses, KVB light rail, S-Bahn and regional trains | Matching GTFS.DE updates |
| Dortmund | Buses, Stadtbahn, H-Bahn, S-Bahn and regional trains | Matching GTFS.DE updates |
| Munich | City and regional buses, trams, U-Bahn, S-Bahn and regional trains | Matching GTFS.DE updates |
| ICE | ICE lines in the German long-distance feed, including cross-border stops | Matching GTFS.DE rail updates |

Berlin, Hamburg, Cologne, Dortmund and Munich include complete trips with at least one stop in the respective city. For example, the Munich network includes S-Bahn trips to the airport. The Bremen area includes VBN services around Bremen, Oldenburg, Delmenhorst and Bremerhaven, plus regional trains serving local hubs. A vehicle can travel beyond these areas.

## Android

Version 2.0 includes all networks, stop favorites, the place search and the ICE map.

Install the signed `Takt.apk` on a 64-bit ARM or x86 device running Android 8.0 or later with an up-to-date Android System WebView. The phone runs the map, timetable processing and route planner locally. No PC or separate server is needed.

On first launch or upgrade, confirm the download over Wi-Fi. Allow about 310 MB for the timetable archives, plus space for updates. Daily refreshes can use a similar amount. Networks load one at a time to limit peak memory use. Map tiles and predictions require internet access. Live polling pauses when the app is in the background.

Select **Extra predictions** to include more local services in Hamburg, Cologne, Dortmund and Munich. The shared download is about 300 MB and repeats when the source changes. To change the setting, tap the status indicator and choose **Manage timetable downloads and extra predictions**. Rail, VBB and VBN predictions work independently of this option.

### Build the APK on Windows

Install Go 1.26.4 or newer, JDK 21, Android SDK Platform 36, Build Tools 36.1.0 and Android NDK r30. Set `JAVA_HOME`, `ANDROID_SDK_ROOT` and `ANDROID_NDK_HOME` to those installations. From the repository root, run the following in PowerShell.

```powershell
.\android\build.ps1
```

The script compiles both native libraries, packages the web assets, then signs and verifies `outputs\Takt.apk`. On the first build it creates a private signing key in `$HOME\.android\takt` and stores its password using Windows DPAPI. Use the same Windows account and key directory for updates. Use `-KeyDir` to choose another private location. Keep the key and password files out of version control.

## GitHub builds

[Build Takt](https://github.com/Rostbar/Takt-Viewer/actions/workflows/build.yml) tests the app on pull requests and pushes to main. Main pushes and manual runs also provide `Takt.exe` and `Takt-Test.apk` as artifacts for 14 days.

**Takt Test** installs alongside the regular Android app. Each run uses a temporary signing key, so uninstall the previous **Takt Test** before installing another test build. This clears its own data. Keep the regular app installed to preserve its settings and favorites. The regular signing key stays on the developer's computer. To make a test build locally, use `.\android\build.ps1 -TestBuild`.

## Desktop

Install Go 1.26.4 or newer and run the following commands in the repository folder.

```sh
go build -o takt .
./takt
```

On Windows, run `go build -o Takt.exe .` and double-click `Takt.exe`. The app opens [the local map](http://127.0.0.1:8765/) in your browser. On other platforms, open the link manually.

Start with [the overview](http://127.0.0.1:8765/?city=all) or jump straight to [Berlin](http://127.0.0.1:8765/?city=berlin), [Hamburg](http://127.0.0.1:8765/?city=hamburg), [Bremen](http://127.0.0.1:8765/?city=bremen), [Lower Saxony](http://127.0.0.1:8765/?city=niedersachsen), [Cologne](http://127.0.0.1:8765/?city=koeln), [Dortmund](http://127.0.0.1:8765/?city=dortmund) or [Munich](http://127.0.0.1:8765/?city=muenchen). Choose [ICE map](http://127.0.0.1:8765/?city=ice) to see only ICE trains across Germany. Returning to a city restores your local transport filters. Takt remembers the last view in your browser.

The desktop app caches about 310 MB of compressed timetables in the `data` folder next to the executable. It checks for timetable updates daily. For local predictions in Hamburg, Cologne, Dortmund and Munich, the first run also downloads a shared national index of about 291 MB in the background. Takt keeps a compressed subset for the selected operators (about 60 MB) and checks for changes before downloading the index again. Each network becomes available as it finishes loading. Allow some time and memory for processing the timetables. Map tiles, timetable refreshes and live predictions require internet access. No API key is required.

## Explore the network

- Search across all networks by line or stop, or enter a place in Lower Saxony. Region labels distinguish identical line numbers.
- In **Lower Saxony**, select a town on the map or search for a settlement such as [Beverstedt](http://127.0.0.1:8765/?city=niedersachsen&place=beverstedt), **Lunestedt** or **Appeln**. More village labels appear as you zoom in. For places with the same name, a nearby town helps identify the right one. Select the map icon in search results to see stops by straight-line distance from the centre. Close the place with **×** to return to the state overview. The route planner uses individual stops.
- Hanover light rail uses the U-Bahn filter. A Lower Saxony stop can be served by the Bremen or Hamburg network. Regional counts still refer to the timetable provider.
- If no departures are available in the next two hours, the stop board looks up to seven days ahead and shows up to six departures on the next day with service, which may be later today. In Beverstedt, KVG lists routes 41–48 and 59 as [shared taxis requiring a booking](https://kvg-bus.de/cuxhaven/mobilitaet/anruf-sammel-taxi-ast/). Takt marks taxi-only stops, links to the operator from the place and stop panels, and excludes these services from the live bus map and journey planning.
- Find Cologne stops using Köln, Koeln or Cologne. The tram filter includes KVB light rail.
- Choose **U-Bahn** for Dortmund’s Stadtbahn or **H-Bahn** for the university monorail. Search for **DO Hbf**, **TU Dortmund** or **Dortmund Airport**. The map excludes on-demand AST taxis.
- Search for Munich stops using München, Muenchen or Munich. Try **Munich main station**, **Ostbahnhof** or **Marienplatz**.
- Filter by transport mode. The city labels count local trips for each network, including trips outside the current view. ICEs have their own count across Germany. In the ICE-only view, stations served by ICE trains show ICE departures.
- Click the status indicator to see prediction coverage and data timestamps for each network.
- Select a vehicle to isolate its route, stops, predicted times and delays.
- Select a stop to see departures or use it as the start or end of a journey.
- Click the star at a stop to save it. The star next to Search opens your favorites, where you can open a departure board or remove a stop. Empty origin and destination fields also suggest your favorites. Favorites stay in the current browser profile at this address. They are stored by name and location so timetable updates can change internal IDs without losing the saved stops.
- Choose **Plan a route** to compare connections with up to three transfers. Short walks use straight-line distance estimates. The planner can find trips across networks when the available routes connect, such as Bremen to Hamburg on RE4 or RB41. The planner searches a four-hour window (eight hours for stops more than 300 km apart) and includes ICE trips even if both endpoints are local stops. It can combine an S-Bahn, an ICE and another local train. Check actual transfer times and ticket requirements with the operator.

## How positions are estimated

Takt estimates positions by interpolating along the route between the previous departure and the next arrival. When route geometry is missing, Takt interpolates in a straight line between stops. Filled markers use real-time predictions and outlined markers use scheduled times. Reported cancellations and skipped stops are excluded. Positions can differ from actual vehicle locations, especially during disruptions.

ICE labels such as **ICE 28** identify lines. Several individual trains can share a label. Select a marker to see the specific trip, destination and stops. Takt validates predictions against the route, service day, trip and stop order. Without a matching update it uses scheduled times.

The free long-distance timetable omits track geometry. Takt estimates each leg using a simplified graph of OpenStreetMap railway tracks, preferring tracks tagged for the same ICE line. Dashed ICE segments mark straight-line estimates where a plausible path is missing. The graph cannot identify actual diversions or individual tracks in a station. The positions are estimates without onboard GPS.

Cologne uses VRS timetables and route geometry. Dortmund uses the VRR timetable and Munich uses the MVV timetable. For each pair of consecutive stops in Dortmund and Munich, Takt looks for a plausible section of the same line and direction in OpenStreetMap. When a section is missing, it connects the two stops directly.

VRS and VRR both list through trains between Dortmund and Cologne, including RE1 and RE6. When both networks are loaded, Takt takes through services from VRS for each line, direction and service day covered by VRS. Shorter VRR trips remain available.

For these three cities, Takt matches the GTFS.DE local and regional timetables to operator trips using service date, line, stop order, location and time. Only unambiguous matches receive predictions. Local timetables remain usable while this data loads.

Hamburg uses the hvv timetable and route geometry. To translate GTFS.DE rail updates to hvv trips, Takt checks the line, service date, stop order, coordinates and scheduled times. Ambiguous matches are discarded. For buses, U-Bahn trains and ferries, Takt also checks the GTFS.DE local timetable. A vehicle uses scheduled times until a recent update can be matched to its trip. If the real-time feed is unavailable or more than three minutes old, the map falls back to the timetable.

Bremen and Lower Saxony share one Connect timetable download and prediction feed. Takt selects journeys with a stop inside the state boundary and keeps their full itineraries. Trips already covered by the Bremen area count towards Bremen. For buses entering Hamburg, Takt gives priority to hvv when the line runs there on the same day. Regional rail data fills gaps in the Connect timetable. Trains serving Hamburg use hvv. Regional totals reflect the source networks, so a geographic area can contain vehicles counted under neighboring networks.

Takt matches Connect updates using trip IDs and stop sequences, including after midnight. Where published route shapes are missing, Takt uses available OpenStreetMap routes for trains, Hanover light rail and selected bus routes. Coverage depends on the published timetable and reports for each operator.

## Data and credits

Timetables and real-time updates from [Verkehrsverbund Berlin-Brandenburg GmbH (VBB)](https://unternehmen.vbb.de/digitale-services/datensaetze) are adapted under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). See [VBB GTFS Realtime](https://production.gtfsrt.vbb.de/) for feed availability.

Hamburg timetable and routes adapted from [Hamburger Verkehrsverbund GmbH, via Transparenzportal Hamburg](https://suche.transparenz.hamburg.de/dataset?q=hvv+gtfs) under [dl-de/by-2-0](https://www.govdata.de/dl-de/by-2-0). Matching uses the [GTFS.DE local timetable](https://gtfs.de/de/feeds/de_nv/) and the [GTFS.DE regional timetable based on DELFI data](https://gtfs.de/de/feeds/de_rv/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). [GTFS.DE real-time data](https://gtfs.de/de/realtime/) is adapted to hvv trip identifiers under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

Bremen and Lower Saxony timetables adapted from the [VBN feed distributed by Transitous](https://github.com/public-transport/transitous/blob/main/feeds/de.json) and [real-time updates from Verkehrsverbund Bremen/Niedersachsen](https://www.vbn.de/service/entwicklerinfos/open-data-und-open-service) under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). The regional rail timetable and predictions come from GTFS.DE under the licenses above.

Cologne timetable and routes adapted from [Verkehrsverbund Rhein-Sieg GmbH / go.Rheinland](https://www.vrs.de/fuer-unternehmen/open-data-service) under [dl-de/zero-2-0](https://www.govdata.de/dl-de/zero-2-0). Prediction matching uses [GTFS.DE local transport data based on DELFI](https://gtfs.de/de/feeds/de_nv/) and the regional timetable under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

Dortmund timetable adapted from [Verkehrsverbund Rhein-Ruhr AöR (VRR)](https://www.opendata-oepnv.de/ht/de/organisation/verkehrsverbuende/vrr/openvrr/datensaetze?tx_vrrkit_view%5Baction%5D=details&tx_vrrkit_view%5Bcontroller%5D=View&tx_vrrkit_view%5Bdataset_name%5D=soll-fahrplandaten-vrr) under [CC BY](https://opendefinition.org/licenses/cc-by/). Takt checks the VRR catalog for new releases. The status panel shows the date of retrieval and feed version. Matching uses the same GTFS.DE data as Cologne.

Munich timetable adapted from [Münchner Verkehrs- und Tarifverbund GmbH (MVV)](https://www.mvv-muenchen.de/service-hilfe/mvv-content-fuer-entwickler) under [CC BY](https://opendefinition.org/licenses/cc-by/). Open the status indicator to see the retrieval date and MVV feed version. Matching uses the same GTFS.DE local and regional data as Cologne.

The independent route datasets for [Munich](tracks/munich.json.gz), [Dortmund](tracks/dortmund.json.gz) and [Lower Saxony](tracks/niedersachsen.json.gz) are adapted from © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright) under [ODbL 1.0](https://opendatacommons.org/licenses/odbl/1-0/). Export the relevant Overpass query in [tracks/city_routes.py](tracks/city_routes.py) to JSON. Regenerate the bundled routes with `python tracks/city_routes.py dortmund dortmund.json`, `python tracks/city_routes.py munich munich.json` or `python tracks/city_routes.py niedersachsen niedersachsen.json`.

The [place index](web/place-data.js) and [bus routes around Beverstedt](tracks/beverstedt.json.gz) are independent extracts from © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright) under [ODbL 1.0](https://opendatacommons.org/licenses/odbl/1-0/). Export the Overpass queries in [tracks/places.py](tracks/places.py) and [tracks/city_routes.py](tracks/city_routes.py), then run `python tracks/places.py places.json` and `python tracks/city_routes.py beverstedt beverstedt.json`. The place index uses named city, town, village and hamlet nodes inside Lower Saxony. Place search runs locally.

The [Lower Saxony boundary](tracks/lower_saxony.json.gz) is based on [OpenStreetMap relation 62771](https://www.openstreetmap.org/relation/62771) © OpenStreetMap contributors under ODbL 1.0. Export the query in [tracks/lower_saxony.py](tracks/lower_saxony.py) and run `python tracks/lower_saxony.py lower_saxony.json`.

The ICE timetable is adapted from [GTFS.DE long-distance data based on DELFI](https://gtfs.de/de/feeds/de_fv/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The same [GTFS.DE predictions](https://gtfs.de/de/realtime/) serve Hamburg, Bremen, Lower Saxony, Cologne, Dortmund, Munich and ICE under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

The independent [track graph](tracks/ice.json.gz) is adapted from © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright) under [ODbL 1.0](https://opendatacommons.org/licenses/odbl/1-0/). It contains simplified railway segments from ICE and other long-distance route relations, including shared tracks. The graph is bundled with the executable. To regenerate it, export the two Overpass queries in [tracks/prepare.py](tracks/prepare.py) as JSON and run `python tracks/prepare.py ice.json other.json` before building.

Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Tiles and styles by [OpenFreeMap](https://openfreemap.org/) and [OpenMapTiles](https://openmaptiles.org/). Bundled licenses cover [MapLibre GL JS](web/MapLibre-LICENSE.txt), [Leaflet](web/Leaflet-LICENSE.txt) and [DM Sans](web/DM-Sans-LICENSE.txt).

