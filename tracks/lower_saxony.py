"""Extract Lower Saxony's boundary, including the Bremen and Bremerhaven holes.

Run python tracks/lower_saxony.py lower_saxony.json on this Overpass export:
[out:json][timeout:135];rel["ISO3166-2"="DE-NI"][admin_level=4];out geom;

Source © OpenStreetMap contributors, ODbL 1.0.
"""
import gzip
import json
import sys
from collections import Counter
from pathlib import Path


with open(sys.argv[1], encoding="utf-8") as source:
    data = json.load(source)
if "remark" in data:
    raise ValueError(data["remark"])
relation, = data["elements"]
if relation["tags"].get("ISO3166-2") != "DE-NI":
    raise ValueError("Expected the Lower Saxony boundary")

# Ray crossings do not depend on way order or direction. Preserve the full
# precision and check for gaps in each set of rings before writing.
ways = []
for role in ("outer", "inner"):
    ends = Counter()
    for member in relation["members"]:
        if member["role"] != role:
            continue
        points = [(p["lat"], p["lon"]) for p in member["geometry"]]
        ends.update([points[0], points[-1]])
        ways.append(points)
    if not ends or any(n % 2 for n in ends.values()):
        raise ValueError(f"Incomplete {role} boundary")

export = {"source": "© OpenStreetMap contributors, ODbL 1.0",
          "date": data["osm3s"]["timestamp_osm_base"], "ways": ways}
with gzip.GzipFile(Path(__file__).with_suffix(".json.gz"), "wb", mtime=0) as out:
    out.write(json.dumps(export, separators=(",", ":")).encode())
