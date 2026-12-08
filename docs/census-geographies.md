# Census boundaries and rental locations

RentSay links existing rental coordinates to independently published polygons. A place can cross a county boundary, a metropolitan area can span states, and school and political districts may overlap. A point on a shared boundary can match both areas. Each match retains its dataset, vintage and GEOID. GEOIDs are strings, including their leading zeroes.

The default annual reference is the Census Bureau's 2025 national cartographic release. Its 1:500,000 polygons are simplified and clipped along coastlines. This is suitable for approximate directory coverage. Parcel ownership and legal district determinations require their respective authoritative records. The 2025 state file includes DC, American Samoa, Guam, the Northern Mariana Islands, Puerto Rico and the United States Virgin Islands. Each other layer has its own geographic coverage. [Census cartographic boundary files](https://www.census.gov/geographies/mapping-files/time-series/geo/cartographic-boundary.2025.html)

## Published national coverage

On December 8, 2026, the production registry reported **434,488 geographic records across eight national layers**. The 2025 release contributed 56 states and equivalents, 3,235 counties and equivalents, 32,629 places, 36,360 county subdivisions, 935 metropolitan and micropolitan areas, 85,184 census tracts and 242,298 block groups. The 2020 release contributed 33,791 ZIP Code Tabulation Areas. A record counts one area in one layer. The online registry lists each source file and its last successful import. [Live layer counts and vintages](https://rentsay.com/api/geographies/layers)

## Import jobs

The pilot also schedules national county subdivisions, metropolitan and micropolitan areas, ZIP Code Tabulation Areas, tracts and block groups for 08:17 UTC on the tenth of each month. Each source commits independently. The job defers the next layer if the shared data disk has less than 6 GiB free. The public layer registry reports which imports have completed. [Live source registry](https://rentsay.com/api/geographies/layers)

On the Compose pilot, apply migrations and grants before running the monthly job for the first time. The optional Census container uses the worker database role. Each job fetches only the requested layers.

```sh
cd /opt/rentsay
sudo bash deploy/refresh-census.sh
sudo bash deploy/refresh-census.sh --layers cousub,cbsa,cd119
sudo bash deploy/refresh-census.sh --vintage 2020 --layers zcta520,ua20,puma20,vtd
sudo bash deploy/refresh-census.sh --product tiger --scope 11 --layers tract,bg,puma20,tabblock20
```

The default refresh checks the three nationwide core files at 08:17 UTC on the ninth day of each month. It holds a database advisory lock per dataset and uses the publisher's Last-Modified header when available. SHA-256 detects identical content. Each complete, validated archive replaces its own prior snapshot in one transaction. An unsuccessful refresh retains the published snapshot. Older vintages coexist under different dataset IDs.

The loader checks shapefile row counts, unique identifiers, source projection, polygon type and archive limits. For the nationwide core files it also checks minimum expected coverage. It reads the declared NAD83 geometry, transforms to WGS84 with PostGIS, repairs invalid polygon geometry and subdivides shapes for indexed point queries. It limits a download to 512 MiB, extracted components to 2 GiB and records to 300,000. Very large state block files require a reviewed increase or a smaller geographic source. No national block import runs by default.

Other supported national layers include county subdivisions, metropolitan/micropolitan areas, legislative districts, tribal areas, school districts, tracts and block groups. The 2020 cartographic product publishes ZCTAs, PUMAs, voting districts and a corrected urban area product. State-scoped TIGER/Line reads the polygon products listed in the [loader](../tools/census/import_boundaries.py), including census blocks. District session numbers and geography vintages are explicit. A future release requires an operator to select and validate its vintage. [TIGER/Line source](https://www.census.gov/geographies/mapping-files/time-series/geo/tiger-line-file.2025.html) · [Decennial cartographic products](https://www.census.gov/geographies/mapping-files/time-series/geo/cartographic-boundary.2020.html)

For local development, install the pinned requirements in a Python 3.12 virtual environment, use the existing `DATABASE_URL`, run `go run ./cmd/migrate` and execute `python tools/census/import_boundaries.py`. The importer never downloads property addresses.

## Explorer and API

Open `/coverage/geographies` for the published layers and a name/GEOID search. The property record links directly to the regions containing its rental coordinates. Addresses without a point have an explicit empty state. A record appears in another area's results only when its recorded point is covered by that area's geometry.

- `GET /api/geographies/layers` returns the source URL, layer, vintage, scope, checksum, count and check/import dates.
- `GET /api/geographies?q=Louisville&layer=place&state_fips=21&limit=40` returns matching geographies. Use the returned cursor as `after` for the next page. Omitting a filter includes all imported layers and vintages.
- `GET /api/geographies/cartographic-2025-us-state/21` returns one GeoJSON feature with the published polygon, identity and source.
- `GET /api/properties/{id}/geographies` returns all covering areas across imported layers. The PostGIS view uses the current property point, without geographic join rows that can go stale.

The local core import read 56 states/equivalents, 3,235 counties/equivalents and 32,629 places. Of 377,689 indexed rental records on this run, 377,333 had a point; 377,319 matched a state and a county and 365,854 matched a place. The core archives totaled 36.3 MiB. Stored core geometry took approximately 51.5 MiB and its 57,148 indexed polygon pieces took 52.6 MiB of geometry payload. Budget additional room for table rows, indexes, WAL, replication and future refreshes.
