"""Measure migration 028's SQL candidate selection, independently of API card rendering."""

import argparse
import json
import math
import os
import random
import statistics
import time

import psycopg


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rows", type=int, default=100_000)
    parser.add_argument("--samples", type=int, default=30)
    args = parser.parse_args()
    if not 1000 <= args.rows <= 10_000_000 or not 5 <= args.samples <= 500:
        parser.error("Use 1,000–10,000,000 rows and 5–500 samples.")
    with psycopg.connect(os.environ["DATABASE_URL"], autocommit=True) as db:
        if db.info.host not in ("localhost", "127.0.0.1", "::1"):
            raise ValueError("Use a local PostgreSQL database")
        db.execute("SET statement_timeout='20min'")
        db.execute("SET max_parallel_workers_per_gather=0")
        db.execute(
            "CREATE TEMP TABLE prefix_rentals(id bigint PRIMARY KEY, address text NOT NULL, state char(2) NOT NULL)"
        )
        db.execute(
            """INSERT INTO prefix_rentals SELECT n,
          (1+(n-1)/25)||' '||(ARRAY['Juniper Street','Oak Lane','Chestnut Avenue','Lake Road','Poplar Street'])[1+(n/5)%%5],
          (ARRAY['NY','MA','MN','KY','CA'])[1+n%%5] FROM generate_series(1,%s)n""",
            (args.rows,),
        )
        db.execute(
            "CREATE INDEX prefix_rentals_address ON prefix_rentals USING spgist(lower(address)); ANALYZE prefix_rentals"
        )
        # Match the API's numbered-address prefix branch, including the state and cursor filters.
        sql = """WITH prefix AS MATERIALIZED (SELECT id FROM prefix_rentals WHERE lower(address) ^@ %s),
          page AS MATERIALIZED (SELECT id FROM prefix_rentals p JOIN prefix USING(id)
          WHERE id>%s AND state=%s ORDER BY id LIMIT %s)
          SELECT p.id FROM page JOIN prefix_rentals p USING(id) ORDER BY p.id"""
        rng = random.Random(202512)
        times = []
        for i in range(args.samples + 3):
            record = rng.randint(1, args.rows)
            address, state = db.execute(
                "SELECT lower(address),state FROM prefix_rentals WHERE id=%s", (record,)
            ).fetchone()
            params = (address, 0, state, 25)
            started = time.perf_counter_ns()
            ids = db.execute(sql, params).fetchall()
            elapsed = (time.perf_counter_ns() - started) / 1e6
            if (record,) not in ids:
                raise AssertionError(
                    "Expected rental was absent from the candidate page"
                )
            if i >= 3:
                times.append(elapsed)
        plan = db.execute("EXPLAIN (FORMAT JSON) " + sql, params).fetchone()[0]
        if "prefix_rentals_address" not in json.dumps(plan):
            raise AssertionError("Planner did not select the dedicated address index")
        index_bytes = db.execute(
            "SELECT pg_relation_size('prefix_rentals_address')"
        ).fetchone()[0]
        print(
            json.dumps(
                {
                    "rows": args.rows,
                    "samples": len(times),
                    "p50_ms": round(statistics.median(times), 2),
                    "p95_ms": round(sorted(times)[math.ceil(len(times) * 0.95) - 1], 2),
                    "prefix_index_bytes": index_bytes,
                }
            )
        )


if __name__ == "__main__":
    main()
