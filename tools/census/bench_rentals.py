"""Benchmark synthetic rental lookups against local, published Census boundaries."""

import argparse
import json
import math
import os
import random
import statistics
import time

import psycopg


def prepare(db, count):
    # Session-local tables keep every synthetic record outside the directory.
    db.execute("""CREATE TEMP TABLE bench_property(
        id bigint PRIMARY KEY, identity_key text UNIQUE NOT NULL, address text NOT NULL,
        city text NOT NULL, state char(2) NOT NULL, zip text NOT NULL, point geography(Point,4326),
        updated_at timestamptz NOT NULL DEFAULT now());
        CREATE TEMP TABLE bench_relationship(
        id bigint PRIMARY KEY, landlord_id bigint NOT NULL, property_id bigint NOT NULL, source_id text NOT NULL,
        role text NOT NULL, verification text NOT NULL, observed_at timestamptz NOT NULL DEFAULT now(), withdrawn_at timestamptz);
        CREATE TEMP VIEW bench_membership AS SELECT DISTINCT p.id AS property_id,b.dataset,b.geoid FROM bench_property p
        JOIN census_boundary_parts b ON ST_Covers(b.geom,p.point::geometry) WHERE p.point IS NOT NULL""")
    db.execute(
        """INSERT INTO bench_property(id,identity_key,address,city,state,zip,point)
      SELECT n,'synthetic:'||n,(1+(n-1)/25)||' '||(ARRAY['Juniper Street','Oak Lane','Chestnut Avenue','Lake Road','Poplar Street'])[1+(n/5)%%5],
        c.city,c.state,c.zip,ST_SetSRID(ST_MakePoint(c.lon+((n::bigint*69877)%%2003-1001)*.00005,
        c.lat+((n::bigint*37139)%%1999-999)*.00005),4326)::geography
      FROM generate_series(1,%s) n JOIN (VALUES
        (0,'New York','NY','10001',-73.988,40.750),(1,'Boston','MA','02115',-71.093,42.342),
        (2,'Minneapolis','MN','55404',-93.271,44.960),(3,'Louisville','KY','40203',-85.767,38.236),
        (4,'Oakland','CA','94612',-122.271,37.804)) c(i,city,state,zip,lon,lat) ON c.i=n%%5""",
        (count,),
    )
    db.execute("""INSERT INTO bench_relationship(id,landlord_id,property_id,source_id,role,verification,withdrawn_at)
        SELECT id,1+(id-1)/8,id,'bench','owner','documented',CASE WHEN id%19=0 THEN now() END FROM bench_property;
        CREATE INDEX ON bench_property USING gist(point);
        CREATE INDEX ON bench_property USING gist((point::geometry)) WHERE point IS NOT NULL;
        CREATE INDEX ON bench_property USING gin(lower(address) gin_trgm_ops);
        CREATE INDEX ON bench_property USING gin(lower(city) gin_trgm_ops);
        CREATE INDEX ON bench_property(state,city,zip);
        CREATE INDEX ON bench_property(zip);
        CREATE INDEX ON bench_relationship(landlord_id,property_id);
        CREATE INDEX ON bench_relationship(property_id);
        ANALYZE bench_property; ANALYZE bench_relationship""")


def trial(db, count, samples):
    started = time.monotonic()
    prepare(db, count)
    result = {
        "properties": count,
        "relationships": count,
        "setup_seconds": round(time.monotonic() - started, 2),
        "relation_bytes": db.execute(
            "SELECT pg_total_relation_size('bench_property')+pg_total_relation_size('bench_relationship')"
        ).fetchone()[0],
        "queries": {},
    }
    rng = random.Random(202512)
    ids = [rng.randint(1, count) for _ in range(samples + 3)]
    inputs = [
        db.execute(
            "SELECT id,address,state,ST_X(point::geometry),ST_Y(point::geometry) FROM bench_property WHERE id=%s",
            (i,),
        ).fetchone()
        for i in ids
    ]
    county_by_state = {
        "NY": "36061",
        "MA": "25025",
        "MN": "27053",
        "KY": "21111",
        "CA": "06001",
    }
    queries = [
        (
            "property_id",
            "SELECT id,address,city,state,zip FROM bench_property WHERE id=%s",
            lambda r: (r[0],),
        ),
        (
            "address_and_state",
            "SELECT id,address FROM bench_property WHERE state=%s AND lower(address) LIKE %s ORDER BY id LIMIT 24",
            lambda r: (r[2], r[1].lower() + "%"),
        ),
        (
            "nearby_3km",
            """WITH center AS (SELECT ST_SetSRID(ST_MakePoint(%s,%s),4326)::geography p)
          SELECT id,address FROM bench_property,center WHERE ST_DWithin(point,center.p,3000)
          ORDER BY point <-> center.p LIMIT 24""",
            lambda r: (r[3], r[4]),
        ),
        (
            "landlord_portfolio",
            """SELECT p.id,p.address,x.role FROM bench_relationship x JOIN bench_property p ON p.id=x.property_id
          WHERE x.landlord_id=%s AND x.withdrawn_at IS NULL ORDER BY p.id LIMIT 24""",
            lambda r: (1 + (r[0] - 1) // 8,),
        ),
        (
            "property_to_areas",
            "SELECT dataset,geoid FROM bench_membership WHERE property_id=%s ORDER BY dataset,geoid",
            lambda r: (r[0],),
        ),
        (
            "county_to_property_page",
            """SELECT p.id,p.address,p.city,p.zip FROM bench_membership m JOIN bench_property p ON p.id=m.property_id
          WHERE m.dataset='cartographic-2025-us-county' AND m.geoid=%s AND p.id>%s ORDER BY p.id LIMIT 24""",
            lambda r: (
                county_by_state[r[2]],
                r[0] // 2,
            ),
        ),
        (
            "county_page_bounded_prefix",
            """WITH target AS MATERIALIZED
          (SELECT dataset,geoid,geom FROM census_geographies WHERE dataset='cartographic-2025-us-county' AND geoid=%s),
          prefix AS MATERIALIZED (SELECT id,address,city,zip,point FROM bench_property WHERE id>%s ORDER BY id LIMIT 512),
          early AS MATERIALIZED (SELECT p.id,p.address,p.city,p.zip FROM prefix p,target t WHERE ST_Covers(t.geom,p.point::geometry)
            ORDER BY p.id LIMIT 24),
          rest AS (SELECT p.id,p.address,p.city,p.zip FROM bench_membership m
            JOIN bench_property p ON p.id=m.property_id WHERE m.dataset='cartographic-2025-us-county'
            AND m.geoid=%s AND (SELECT count(*) FROM early)<24
            AND p.id>(SELECT max(id) FROM prefix) ORDER BY p.id LIMIT 24)
          SELECT * FROM early UNION ALL SELECT * FROM rest ORDER BY id LIMIT 24""",
            lambda r: (
                county_by_state[r[2]],
                r[0] // 2,
                county_by_state[r[2]],
            ),
        ),
    ]
    county_pages = []
    for label, sql, params in queries:
        times = []
        sizes = []
        for i, record in enumerate(inputs):
            t = time.perf_counter_ns()
            rows = db.execute(sql, params(record)).fetchall()
            elapsed = (time.perf_counter_ns() - t) / 1e6
            if label == "county_to_property_page":
                county_pages.append(rows)
            if label == "county_page_bounded_prefix" and rows != county_pages[i]:
                raise AssertionError(
                    "Alternative county lookup returned a different page"
                )
            if i >= 3:
                times.append(elapsed)
                sizes.append(len(rows))
        ordered = sorted(times)
        result["queries"][label] = {
            "samples": samples,
            "p50_ms": round(statistics.median(times), 2),
            "p95_ms": round(ordered[math.ceil(samples * 0.95) - 1], 2),
            "returned_rows": [min(sizes), max(sizes)],
        }
        print(count, label, result["queries"][label], flush=True)
    return result


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--sizes", default="100000,1000000")
    p.add_argument("--samples", type=int, default=30)
    args = p.parse_args()
    sizes = [int(x) for x in args.sizes.split(",")]
    if not 5 <= args.samples <= 500 or not all(1000 <= x <= 10_000_000 for x in sizes):
        p.error("Choose samples 5–500 and sizes 1,000–10,000,000.")
    results = []
    for size in sizes:
        with psycopg.connect(os.environ["DATABASE_URL"], autocommit=True) as db:
            if db.info.host not in ("localhost", "127.0.0.1", "::1"):
                raise ValueError("Use a local PostgreSQL database")
            db.execute("SET statement_timeout='20min'")
            db.execute("SET max_parallel_workers_per_gather=0")
            required = db.execute(
                "SELECT records FROM census_boundary_sources WHERE dataset='cartographic-2025-us-county'"
            ).fetchone()
            if not required:
                raise RuntimeError(
                    "Import national Census counties before benchmarking"
                )
            results.append(trial(db, size, args.samples))
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    main()
