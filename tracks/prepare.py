"""Convert an Overpass export to the independent, simplified ICE track graph.

Run from the repository root with python tracks/prepare.py ice.json other.json.
Overpass queries for ICE routes and additional shared tracks, respectively:
[out:json][timeout:135];
rel[route=train][ref~"^ICE"](47,5.7,55.2,15.2);
out body; way(r)[railway=rail];out skel geom;
[out:json][timeout:135];
rel[route=train][ref~"^(IC |FLX |EC )[0-9]"](47.35,6.0,54.95,14.95);
out body; way(r)[railway=rail];out skel geom;
Source © OpenStreetMap contributors, ODbL 1.0.
"""
import gzip
import json
import sys
from collections import defaultdict

elements = {}
dates = []
for arg in sys.argv[1:]:
    with open(arg, encoding="utf-8") as source:
        data = json.load(source)
    if "remark" in data:
        raise ValueError(data["remark"])
    dates.append(data["osm3s"]["timestamp_osm_base"])
    for element in data["elements"]:
        elements[element["type"], element["id"]] = element

# Retain shared track junctions, the set of lines and the shape of each way.
refs = defaultdict(set)
nodes = {}
adj = defaultdict(dict)
for relation in elements.values():
    if relation["type"] == "relation":
        for m in relation["members"]:
            if m["type"] == "way":
                refs[m["ref"]].add(relation["tags"]["ref"])

for way in elements.values():
    if way["type"] != "way" or way["id"] not in refs:
        continue
    bounds = way["bounds"]
    if bounds["minlat"] > 56 or bounds["maxlat"] < 45 or bounds["minlon"] > 18 or bounds["maxlon"] < 2:
        continue
    for node, p in zip(way["nodes"], way["geometry"]):
        nodes[node] = (round(p["lat"], 5), round(p["lon"], 5))
    for a, b in zip(way["nodes"], way["nodes"][1:]):
        adj[a][b] = adj[b][a] = refs[way["id"]]


def simplify(points):
    """Douglas-Peucker with a 12 m tolerance. Keep vertices near stations."""
    if len(points) < 3:
        return points
    lat, lon = points[0]
    dx = (points[-1][0] - lat) * 111000
    dy = (points[-1][1] - lon) * 71000
    length2 = dx * dx + dy * dy
    if length2 > 500**2:
        split = len(points) // 2
    else:
        worst, split = 12**2, 0
        for i, (x, y) in enumerate(points[1:-1], 1):
            x, y = (x - lat) * 111000, (y - lon) * 71000
            f = min(1, max(0, (x * dx + y * dy) / (length2 or 1)))
            d = (x - f * dx)**2 + (y - f * dy)**2
            if d > worst:
                worst, split = d, i
        if not split:
            return [points[0], points[-1]]
    return simplify(points[:split+1])[:-1] + simplify(points[split:])


def junction(v):
    return len(adj[v]) != 2 or len(set(map(frozenset, adj[v].values()))) != 1


ends = {v for v in adj if junction(v)}
segments = []
# Visit junctions first. The second pass covers any isolated loops.
for first in sorted(adj, key=lambda x: (x not in ends, x)):
    while adj[first]:
        current = first
        path = [nodes[first]]
        while adj[current]:
            nxt, lines = adj[current].popitem()
            del adj[nxt][current]
            path.append(nodes[nxt])
            current = nxt
            if current in ends:
                break
        segments.append({"lines": sorted(lines), "points": simplify(path)})

graph = {"source": "© OpenStreetMap contributors, ODbL 1.0",
         "date": min(dates), "segments": segments}
print(graph["date"], len(segments), "segments")
with gzip.GzipFile("tracks/ice.json.gz", "wb", mtime=0) as out:
    out.write(json.dumps(graph, separators=(",", ":")).encode())
