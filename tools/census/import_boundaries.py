"""Load a complete US Census polygon product atomically into RentSay PostGIS."""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import tempfile
import time
import urllib.error
import urllib.request
import zipfile

import psycopg
import shapefile


BASE = "https://www2.census.gov/geo/tiger"
CB_LAYERS = set("state county place cousub tract bg cd119 concity cbsa csa metdiv region division elsd scsd unsd sldl sldu aiannh aitsn tbg ttract".split())
CB_DECENNIAL = {"ua20": "ua20_corrected", "zcta520": "zcta520", "puma20": "puma20", "vtd": "vtd"}
TIGER_NATIONAL = set("state county cbsa csa metdiv zcta520 uac20 tbg ttract".split())
TIGER_BY_STATE = set("place cousub tract bg cd119 concity elsd scsd unsd sldl sldu puma20 tabblock20".split())
STATE_FIPS = set("01 02 04 05 06 08 09 10 11 12 13 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31 32 33 34 35 36 37 38 39 40 41 42 44 45 46 47 48 49 50 51 53 54 55 56 60 66 69 72 78".split())
MAX_ZIP = 512 * 1024**2
MAX_UNPACKED = 2 * 1024**3
MAX_RECORDS = 300_000


def product_url(product, vintage, layer, scope):
    if not 2020 <= vintage <= datetime.date.today().year:
        raise ValueError("unsupported Census vintage")
    if scope != "us" and scope not in STATE_FIPS:
        raise ValueError("scope must be us or a state or territory FIPS code")
    if product == "cartographic" and scope == "us" and layer in CB_LAYERS:
        return f"{BASE}/GENZ{vintage}/shp/cb_{vintage}_us_{layer}_500k.zip"
    if product == "cartographic" and vintage == 2020 and scope == "us" and layer in CB_DECENNIAL:
        return f"{BASE}/GENZ2020/shp/cb_2020_us_{CB_DECENNIAL[layer]}_500k.zip"
    if product == "tiger" and ((scope == "us" and layer in TIGER_NATIONAL) or
                               (scope in STATE_FIPS and layer in TIGER_BY_STATE)):
        directory = "CD" if layer.startswith("cd") else layer.upper()
        return f"{BASE}/TIGER{vintage}/{directory}/tl_{vintage}_{scope}_{layer}.zip"
    raise ValueError(f"unsupported layer or scope: {product} {layer} {scope}")


def download(url, path, last_modified):
    headers = {"User-Agent": "RentSay-Census-Importer/1.0 (https://rentsay.com/coverage)"}
    if last_modified:
        headers["If-Modified-Since"] = last_modified
    try:
        response = urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=45)
    except urllib.error.HTTPError as error:
        if error.code == 304 and last_modified:
            return None
        raise
    deadline = time.monotonic() + 600
    digest = hashlib.sha256()
    with response, path.open("wb") as output:
        if not response.geturl().startswith(BASE + "/"):
            raise ValueError("unexpected Census download location")
        for block in iter(lambda: response.read(256 * 1024), b""):
            if output.tell() + len(block) > MAX_ZIP or time.monotonic() > deadline:
                raise ValueError("Census download exceeded its size or time limit")
            output.write(block)
            digest.update(block)
        return digest.hexdigest(), response.headers.get("Last-Modified")


def unpack(path):
    shape = path.with_suffix(".shp")
    with zipfile.ZipFile(path) as archive:
        if sum(entry.file_size for entry in archive.infolist()) > MAX_UNPACKED:
            raise ValueError("Census archive exceeds the unpacked limit")
        for suffix in (".shp", ".shx", ".dbf", ".prj"):
            dest = shape.with_suffix(suffix)
            with archive.open(dest.name) as src, dest.open("wb") as output:
                shutil.copyfileobj(src, output, length=256 * 1024)
    # Census shapefiles report NAD83 longitude/latitude. Transform in PostGIS.
    projection = shape.with_suffix(".prj").read_text(encoding="ascii").upper()
    if not projection.startswith("GEOGCS") or "NORTH_AMERICAN_1983" not in projection or "DEGREE" not in projection:
        raise ValueError("Census shapefile does not declare the expected NAD83 geographic CRS")
    return shape


def fields(record):
    def first(*keys):
        return next((str(record[k]).strip() for k in keys if record.get(k) not in (None, "")), None)
    geoid = first("GEOID", "GEOID20", "GEOID10")
    if not geoid or not re.fullmatch(r"[A-Za-z0-9./-]{1,50}", geoid):
        raise ValueError("missing or unrecognized Census GEOID")
    name = first("NAMELSAD", "NAMELSAD20", "NAME", "NAME20", "NAMELSAD10", "NAME10") or geoid
    return geoid, first("GEOIDFQ", "GEOIDFQ20", "AFFGEOID20", "AFFGEOID"), name, first("STATEFP", "STATEFP20", "STATEFP10"), first("STUSPS"), first("LSAD", "LSAD20")


def stage(conn, shape, layer, scope):
    conn.execute("""CREATE TEMP TABLE boundary_stage (
      geoid text PRIMARY KEY, geoidfq text, name text NOT NULL, state_fips text, state_code text, lsad text, shape text NOT NULL
    ) ON COMMIT DROP""")
    with shapefile.Reader(str(shape), encoding="utf-8") as reader:
        expected = reader.numRecords
        lower_bound = {"state": 50, "county": 3000, "place": 30000}.get(layer, 1) if scope == "us" else 1
        if not lower_bound <= expected <= MAX_RECORDS or reader.shapeType != shapefile.POLYGON:
            raise ValueError(f"unexpected Census layer size or shape type ({expected}, {reader.shapeType})")
        count = 0
        with conn.cursor().copy("COPY boundary_stage FROM STDIN") as stream:
            for row in reader.iterShapeRecords():
                attr = fields(row.record.as_dict())
                if scope != "us" and attr[3] != scope:
                    raise ValueError(f"unexpected geography outside FIPS {scope}")
                body = row.shape.__geo_interface__
                if body["type"] not in ("MultiPolygon", "Polygon") or not body["coordinates"]:
                    raise ValueError(f"empty/non-polygon geography {attr[0]}")
                stream.write_row((*attr, json.dumps(body, separators=(",", ":"))))
                count += 1
        if count != expected:
            raise ValueError(f"shapefile incomplete ({count}/{expected})")
    return count


def import_layer(conn, product, vintage, layer, scope):
    url = product_url(product, vintage, layer, scope)
    dataset = f"{product}-{vintage}-{scope}-{layer}"
    with conn.transaction(), tempfile.TemporaryDirectory(prefix="rentsay-census-") as temp:
        if not conn.execute("SELECT pg_try_advisory_xact_lock(hashtextextended(%s,0))", (dataset,)).fetchone()[0]:
            raise RuntimeError("another import is active for " + dataset)
        previous = conn.execute("SELECT sha256,last_modified FROM census_boundary_sources WHERE dataset=%s", (dataset,)).fetchone()
        path = Path(temp) / url.split("/")[-1]
        result = download(url, path, previous[1] if previous else None)
        if result is None or (previous and previous[0] == result[0]):
            conn.execute("UPDATE census_boundary_sources SET checked_at=now() WHERE dataset=%s", (dataset,))
            print(dataset, "unchanged", flush=True)
            return
        digest, modified = result
        count = stage(conn, unpack(path), layer, scope)
        conn.execute("""INSERT INTO census_boundary_sources(dataset,vintage,layer,scope,product,source_url,last_modified,sha256,records,imported_at,checked_at)
          VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,now(),now()) ON CONFLICT(dataset) DO UPDATE SET
          source_url=excluded.source_url,last_modified=excluded.last_modified,sha256=excluded.sha256,records=excluded.records,
          imported_at=now(),checked_at=now()""", (dataset,vintage,layer,scope,product,url,modified,digest,count))
        conn.execute("DELETE FROM census_geographies WHERE dataset=%s", (dataset,))
        conn.execute("""INSERT INTO census_geographies(dataset,geoid,geoidfq,name,state_fips,state_code,lsad,geom)
          SELECT %s,geoid,geoidfq,name,state_fips,state_code,lsad,
            ST_Multi(ST_CollectionExtract(ST_MakeValid(ST_Transform(ST_SetSRID(ST_GeomFromGeoJSON(shape),4269),4326)),3))
          FROM boundary_stage""", (dataset,))
        conn.execute("""INSERT INTO census_boundary_parts(dataset,geoid,geom)
          SELECT dataset,geoid,piece.geom FROM census_geographies g
          CROSS JOIN LATERAL ST_Dump(g.geom) shell
          CROSS JOIN LATERAL ST_Subdivide(shell.geom,256) piece(geom) WHERE dataset=%s""", (dataset,))
        conn.execute("ANALYZE census_geographies")
        conn.execute("ANALYZE census_boundary_parts")
    print(dataset, count, digest, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--vintage", type=int, default=2025)
    parser.add_argument("--product", choices=("cartographic","tiger"), default="cartographic")
    parser.add_argument("--scope", default="us")
    parser.add_argument("--layers", default="state,county,place")
    args = parser.parse_args()
    layers = list(dict.fromkeys(args.layers.split(",")))
    for layer in layers:
        product_url(args.product, args.vintage, layer, args.scope)
    with psycopg.connect(os.environ["DATABASE_URL"], autocommit=True) as conn:
        for layer in layers:
            import_layer(conn, args.product, args.vintage, layer, args.scope)


if __name__ == "__main__":
    main()
