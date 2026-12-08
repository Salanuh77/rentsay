# Minneapolis housing rental inspection violations

The City of Minneapolis publishes the CaseViolations ArcGIS layer under CC0 and disclaims the completeness and accuracy of its GIS data. The importer selects the city's `HIS` case type and `HISRENTAL` case group. These records concern housing rental inspections. [Publisher metadata and use conditions](https://www.arcgis.com/home/item.html?id=96f3ea4697a64e0abaa2f33853048e0b) · [Official field schema](https://services.arcgis.com/afSMGVsC7QlRK1kZ/arcgis/rest/services/CaseViolations/FeatureServer/0) · [City explanation of rental violations](https://www.minneapolismn.gov/business-services/licenses-permits-inspections/rental-licenses/tiers/violations/)

## Import a dated window

Apply database migrations and complete the active Minneapolis rental license import before running the command. The CLI accepts a UTC processing interval of 1–31 days with an inclusive start and exclusive end. The default covers the last 30 UTC calendar dates including today.

```sh
go run ./cmd/import-minneapolis-violations -start 2026-11-08 -end 2026-12-08
```

The command requests up to 400 rows per page, spaces page requests, requires monotonically increasing publisher object IDs, and stops before committing if the layer changes mid-scan, a page fails or the interval exceeds 20,000 rows. A transaction uses the same source registration and lock as the authorized provider importer. It reconciles the selected processing window and keeps records from other windows. Reimport a past window to pick up later status changes and removals by the publisher.

## Matching and attribution

The importer matches the full rental address against current `MN/minneapolis-licenses` records. Case and whitespace are normalized. Unit numbers, street components and directionals must match. Exactly one distinct property must qualify. Zero and multiple matches are counted separately. The importer reads the city case identifier, inspection code, processing and resolution dates, the city's status fields, and the public rental address. No personal contact fields or case narratives are requested.

ArcGIS object IDs order pagination. A source record is identified by a digest of city case ID, code, processing timestamp and normalized address. Duplicate observations with the same status and resolution date collapse into one. Conflicting representations of this identifier are withheld.

The database stores the city's processing date, optional resolution date, case status, violation status, public inspection code and timestamp of the source layer version. A blank publisher status remains unknown. This layer supplies no issue date. The public landlord profile uses the issue date and documented effective relationship dates to attribute violations. These processing observations therefore remain attached to the property and do not contribute to a landlord rating or a landlord's attributed violation list.

## Verified local run

On December 7, 2026, two imports of the same 30-day window each fetched 686 rows. Each produced 498 observations attached to 88 unambiguously matched licensed properties. Forty-two observations had an upstream resolution date. The importer excluded 17 rows on field validation, collapsed 165 duplicate rows and withheld one conflicting identity. Three observations lacked a matching licensed address and one matched several properties. The publisher reported 106,190 rows in the full rental inspection group across all processing dates.

Run `go test ./internal/municipal` for the publisher fixtures and `go test ./acceptance -run TestMunicipalRentalViolations` with `TEST_DATABASE_URL` for the database checks. The latter covers same-address ambiguity, unit mismatches, repeated imports, dated reconciliation and attribution boundaries.
