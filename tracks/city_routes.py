"""Extract directed transit routes from an Overpass export, independent of GTFS.

Munich: python tracks/city_routes.py munich munich.json
[out:json][timeout:135];
(rel[route~"^(tram|subway|bus)$"][ref](48.05,11.36,48.26,11.78);
 rel[route=train][ref~"^(S|RB|RE) *[0-9]"](48.05,11.36,48.26,11.78););
out body; way(r);out skel geom;

Dortmund: python tracks/city_routes.py dortmund dortmund.json
[out:json][timeout:135];
(rel[route~"^(tram|subway|light_rail|monorail|bus)$"][ref](51.41,7.29,51.61,7.65);
 rel[route=train][ref~"^(S|RB|RE|HB|U) *[0-9]"](51.41,7.29,51.61,7.65););
out body; way(r);out skel geom;

Lower Saxony: python tracks/city_routes.py niedersachsen niedersachsen.json
[out:json][timeout:165];
rel["ISO3166-2"="DE-NI"][admin_level=4];map_to_area->.ni;
(rel[route=train][ref~"^(S|RB|RE|RS) *[0-9]"](area.ni);
 rel[route~"^(light_rail|tram|subway|bus)$"][ref](52.30,9.63,52.46,9.90);
 rel[route=bus][ref](51.50,9.89,51.57,9.99);
 rel[route=bus][ref](52.11,9.91,52.19,9.99););
out body; way(r);out skel geom;

Beverstedt and surrounding villages: python tracks/city_routes.py beverstedt beverstedt.json
[out:json][timeout:100];
rel[route=bus][ref](53.36,8.68,53.51,8.94);
out body; way(r);out skel geom;

Source © OpenStreetMap contributors, ODbL 1.0.
"""
import argparse
import gzip
import json
from collections import defaultdict


def chains(ways):
    """Orient the ways in route order, breaking at gaps in the OSM data."""
    chain = []
    for i, way in enumerate(ways):
        if chain and chain[-1] not in (way[0], way[-1]):
            yield chain
            chain = []
        if not chain:
            if i + 1 < len(ways) and way[0] in (ways[i + 1][0], ways[i + 1][-1]):
                way = way[::-1]
            chain = way[:]
        else:
            chain.extend(way[1:] if chain[-1] == way[0] else way[-2::-1])
    if chain:
        yield chain


def simplify(points, tolerance):
    """Douglas-Peucker in local coordinates, preserving sharp turns."""
    lat, lon = points[0]
    dx = (points[-1][0] - lat) * 111000
    dy = (points[-1][1] - lon) * 74000
    length2 = dx * dx + dy * dy
    worst, split = tolerance ** 2, 0
    for i, (x, y) in enumerate(points[1:-1], 1):
        x, y = (x - lat) * 111000, (y - lon) * 74000
        f = min(1, max(0, (x * dx + y * dy) / (length2 or 1)))
        d = (x - f * dx)**2 + (y - f * dy)**2
        if d > worst:
            worst, split = d, i
    if not split:
        return [points[0], points[-1]]
    return simplify(points[:split+1], tolerance)[:-1] + simplify(points[split:], tolerance)


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("city", choices=("munich", "dortmund", "niedersachsen", "beverstedt"))
parser.add_argument("export")
args = parser.parse_args()
with open(args.export, encoding="utf-8") as source:
    data = json.load(source)
if "remark" in data:
    raise ValueError(data["remark"])
ways = {e["id"]: e for e in data["elements"] if e["type"] == "way"}
lines = defaultdict(set)
for relation in data["elements"]:
    if relation["type"] != "relation":
        continue
    tags = relation["tags"]
    mode = tags["route"]
    ref = tags["ref"].replace(" ", "")
    if args.city == "munich":
        if mode == "bus" and "MVV" not in tags.get("network:short", ""):
            continue
    elif args.city == "beverstedt":
        if mode != "bus" or tags.get("network:short") != "VBN":
            continue
    elif args.city == "niedersachsen":
        # The local timetable classifies Hannover Stadtbahn as U-Bahn.
        network = tags.get("network:short", tags.get("network"))
        if mode in ("light_rail", "tram") and network == "GVH":
            mode = "subway"
        if mode == "bus" and network not in ("GVH", "VSN", "ROSA", "RVHi"):
            continue
    else:
        if mode == "bus" and tags.get("network") == "Flixbus":
            continue
        # The VRR describes Stadtbahn services as U-Bahn and names
        # the university monorail lines HB1 etc. OSM uses H1 etc.
        if ref.startswith("U") and mode in ("tram", "light_rail"):
            mode = "subway"
        if mode == "monorail" and ref in ("H1", "H2", "H3"):
            ref = "HB" + ref[1:]
        ref = ref.removesuffix("(RRX)")
    line = mode + "/" + ref
    parts = [ways[m["ref"]] for m in relation["members"]
             if m["type"] == "way" and m["role"] in ("", "forward", "backward")]
    coords = {node: (round(p["lat"], 5), round(p["lon"], 5))
              for w in parts for node, p in zip(w["nodes"], w["geometry"])}
    for chain in chains([w["nodes"] for w in parts]):
        route = simplify([coords[i] for i in chain], 5 if mode == "train" else 2.5)
        if len(route) > 2:
            lines[line].add(tuple(route))

export = {"source": "© OpenStreetMap contributors, ODbL 1.0",
          "date": data["osm3s"]["timestamp_osm_base"],
          "lines": {key: sorted(lines[key]) for key in sorted(lines)}}
print(export["date"], len(lines), "lines")
with gzip.GzipFile(f"tracks/{args.city}.json.gz", "wb", mtime=0) as out:
    out.write(json.dumps(export, separators=(",", ":")).encode())
