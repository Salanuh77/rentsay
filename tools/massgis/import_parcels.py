"""MassGIS multifamily parcel facts. Download only the assessed rental-site fields."""
import json
import os
import time
from urllib.parse import urlencode
from urllib.request import Request, urlopen

import psycopg

LAYER = "https://services1.arcgis.com/hGdibHYSPO59RG1h/ArcGIS/rest/services/Massachusetts_Property_Tax_Parcels/FeatureServer/0"
FILTER = "USE_CODE IN ('111','112')"
FIELDS = "OBJECTID,TOWN_ID,LOC_ID,PROP_ID,FY,USE_CODE,SITE_ADDR,CITY,ZIP,YEAR_BUILT,BLD_AREA,UNITS"


def fetch(params):
    url = LAYER + "/query?" + urlencode({"f": "json", **params})
    for attempt in range(3):
        try:
            with urlopen(Request(url, headers={"User-Agent": "RentSay/1.0 (rentsay.com)"}), timeout=45) as response:
                data = json.loads(response.read(4_000_001))
            if "error" in data:
                raise RuntimeError(data["error"].get("message", "MassGIS query failed"))
            return data
        except OSError:
            if attempt == 2:
                raise
            time.sleep(2 ** attempt)


def read_rows(get=fetch):
    count = get({"where": FILTER, "returnCountOnly": "true"})["count"]
    if not 0 < count <= 400_000:
        raise ValueError("Unexpected statewide assessment count")
    rows, cursor, seen = [], 0, 0
    while seen < count:
        page = get({"where": f"{FILTER} AND OBJECTID > {cursor}", "returnGeometry": "false",
                    "outFields": FIELDS, "orderByFields": "OBJECTID ASC", "resultRecordCount": 1000})
        if not page.get("features"):
            raise ValueError("Incomplete statewide snapshot")
        for feature in page["features"]:
            a = feature["attributes"]
            if a["OBJECTID"] <= cursor:
                raise ValueError("Parcel cursor failed to advance")
            cursor = a["OBJECTID"]
            seen += 1
            if all(a[k] for k in ("TOWN_ID", "LOC_ID", "PROP_ID", "FY", "SITE_ADDR", "CITY")):
                positive = lambda v: v if v and v > 0 else None
                rows.append((a["TOWN_ID"], a["LOC_ID"], a["PROP_ID"], a["FY"], a["USE_CODE"],
                             a["SITE_ADDR"], a["CITY"], (a["ZIP"] or "").strip(),
                             positive(a["YEAR_BUILT"]),positive(a["BLD_AREA"]),positive(a["UNITS"])))
    if seen != count or not rows or get({"where": FILTER, "returnCountOnly": "true"})["count"] != count:
        raise ValueError("Statewide record count changed during refresh")
    return rows


def publish(db, rows):
    with db.cursor() as cur:
        cur.execute("SELECT pg_advisory_xact_lock(hashtextextended('massgis-assessments',0))")
        cur.execute("CREATE TEMP TABLE incoming (LIKE ma_apartment_assessments INCLUDING DEFAULTS) ON COMMIT DROP")
        cols = "town_id,loc_id,assessor_id,fiscal_year,use_code,street,city,zip,year_built,building_sqft,units"
        with cur.copy(f"COPY incoming ({cols}) FROM STDIN") as dest:
            for row in rows:
                dest.write_row(row)
        # Several geometry rows may represent one tax record. Omit conflicting
        # assessment values, then require a unique record for each rental site.
        cur.execute("DELETE FROM ma_rental_assessments")
        cur.execute("DELETE FROM ma_apartment_assessments")
        cur.execute(f"""WITH variants AS (SELECT DISTINCT {cols} FROM incoming),
          checked AS (SELECT *, count(*) OVER(PARTITION BY town_id,loc_id,assessor_id) AS copies FROM variants)
          INSERT INTO ma_apartment_assessments ({cols}) SELECT {cols} FROM checked WHERE copies=1""")
        records = cur.rowcount
        cur.execute("""WITH sites AS MATERIALIZED (
            SELECT id, atlas_site_street(address) street,lower(trim(city)) city,zip FROM properties
            WHERE state='MA' AND zip ~ '^[0-9]{5}$'
        ), facts AS MATERIALIZED (
            SELECT town_id,loc_id,assessor_id,atlas_site_street(street) street,lower(trim(city)) city,zip
            FROM ma_apartment_assessments
        ), matches AS (
            SELECT s.id,f.town_id,f.loc_id,f.assessor_id,count(*) OVER(PARTITION BY s.id) AS candidates
            FROM sites s JOIN facts f USING(street,city,zip)
        ) INSERT INTO ma_rental_assessments SELECT id,town_id,loc_id,assessor_id FROM matches WHERE candidates=1""")
        return records, cur.rowcount


if __name__ == "__main__":
    records = read_rows()
    with psycopg.connect(os.environ["DATABASE_URL"]) as connection:
        print("Assessed parcels and matched rental addresses:", *publish(connection, records))
