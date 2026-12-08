# Property directory scale checks

The benchmark builds session-local PostgreSQL tables for synthetic rental addresses and landlord relationships. It exercises the same geography polygons and PostGIS functions used by the public API. Closing the database session discards the benchmark tables.

## Measured read latency

Each cell reports median / 95th percentile milliseconds. Each query received three warm-up requests and 30 measured requests through one local database connection, with deterministic address IDs. The county page returns up to 24 rentals ordered by ID. Portfolio reads return seven or eight active relationships.

| Database read | 100,000 rentals | 1 million rentals | 10 million rentals |
| --- | ---: | ---: | ---: |
| Rental by primary ID | 0.19 / 0.41 | 0.20 / 0.67 | 0.11 / 0.22 |
| Street prefix within state, before the dedicated index | 2.28 / 2.76 | 23.45 / 64.65 | 3,872.06 / 5,197.48 |
| Nearest 24 rentals within three kilometers | 25.02 / 31.80 | 4.38 / 7.29 | 6.23 / 16.00 |
| Landlord's active rental addresses | 0.25 / 0.47 | 0.60 / 1.13 | 1.40 / 2.44 |
| Census areas covering one rental | 1.46 / 6.87 | 1.19 / 3.95 | 2.38 / 9.21 |
| County to next 24 rentals | 31.78 / 40.46 | 355.49 / 629.49 | 8,310.37 / 16,335.76 |

Each tier contained one relationship row per rental. Setup took 2.50, 42.92 and 946.8 seconds. The indexed property and relationship relations occupied 53,968,896, 550,567,936 and 5,533,433,856 bytes respectively. The same 20 previously imported Census datasets supplied 291,716 official boundaries at all three scales. Some synthetic points land outside a published polygon; containment queries returned zero through 13 areas.

Measurements used PostgreSQL 18.1 and PostGIS 3.7.0 on a Windows laptop with a Ryzen 7 8845HS processor and 16 GB RAM. Rows cluster around New York, Boston, Minneapolis, Louisville and Oakland. Indexes cover property identity, address and city trigrams, state/city/ZIP, geographic points and landlord/property relations. Measurements cover warm single-client SQL reads. HTTP latency, concurrent users, replica lag, failover, and sustained writes require separate validation.

The baseline street benchmark uses a literal street prefix with a state filter. RentSay's original public property search supports a broader combination of address substring, city and ZIP matches. Those queries have different candidate sets. The normal building-search screens now request the dedicated indexed mode for numbered street searches. An empty prefix search automatically falls back to the original lookup. Renters can also choose **Search anywhere in addresses** from a successful prefix search. Existing API callers and numeric cursors retain the original behavior.

A second 10-million-address trial exercised the actual SQL candidate-selection pattern from the indexed mode, including the state and ID cursor filters. Thirty lookups took **0.32 ms median and 0.75 ms p95** on a narrow table containing rental IDs, street addresses and states. PostgreSQL's plan used the SP-GiST text prefix index, which occupied 507,092,992 bytes. Card projection and HTTP rendering were outside this trial. [PostgreSQL SP-GiST text operators](https://www.postgresql.org/docs/18/spgist.html)

The current broad county page remains a scale limitation. A trial that checks the first 512 IDs before a spatial fallback took 0.81 ms median and 2.16 ms p95 on the densely clustered 10-million-row dataset. Another formulation of that fallback exceeded ten seconds on a real sparse first page. The region API continues to use the validated spatial membership query.

At the observed ten-million-row baseline, simple linear storage extrapolation gives about 55.3 GB at 100 million and 553 GB at one billion rentals with one relationship each. Adding the measured address-prefix index gives approximately 60.4 GB and 604 GB per database copy. These are capacity estimates. Replicated copies, WAL, free space for index builds, photos, source records, user reviews and private evidence add separate requirements.

## Reproduce

Install the [Census loader](census-geographies.md) requirements into an isolated Python environment and import the national 2025 counties. Additional published boundary layers affect property-to-area results and cost. Use a loopback PostgreSQL database with sufficient temporary disk space for relations and index builds.

```sh
python tools/census/bench_rentals.py --sizes 100000,1000000,10000000 --samples 30
python tools/census/bench_address_prefix.py --rows 10000000 --samples 30
```

The scripts emit observed row counts, latency measurements and index sizes. Set the sizes and samples explicitly when comparing releases. The 100-million and billion-row tiers remain untested.
