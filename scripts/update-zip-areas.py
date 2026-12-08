"""Generate small on-demand ZIP lookup files from the U.S. Census Gazetteer."""
import csv
import io
import json
import re
from collections import defaultdict
from pathlib import Path
from urllib.request import urlopen
from zipfile import ZipFile

SOURCE = "https://www2.census.gov/geo/docs/maps-data/data/gazetteer/2026_Gazetteer/2026_Gaz_zcta_national.zip"
OUT = Path(__file__).resolve().parents[1] / "web" / "public" / "geography" / "2026"

def main():
    with urlopen(SOURCE, timeout=45) as response, ZipFile(io.BytesIO(response.read())) as archive:
        with archive.open("2026_Gaz_zcta_national.txt") as data:
            groups = defaultdict(dict)
            for row in csv.DictReader(io.TextIOWrapper(data, encoding="utf8"), delimiter="|"):
                code = row["GEOID"]
                if not re.fullmatch(r"[0-9]{5}", code) or code in groups[code[:2]]:
                    raise ValueError("Unexpected ZIP area identifier")
                groups[code[:2]][code] = [round(float(row["INTPTLAT"]), 4), round(float(row["INTPTLONG"]), 4)]
    if sum(map(len, groups.values())) < 30000:
        raise ValueError("Incomplete Gazetteer")
    OUT.mkdir(parents=True, exist_ok=True)
    for prefix, entries in groups.items():
        (OUT / (prefix + ".json")).write_text(json.dumps(entries, sort_keys=True, separators=(",", ":")) + "\n", encoding="ascii")
    print(sum(map(len, groups.values())), "ZIP areas")

if __name__ == "__main__":
    main()
