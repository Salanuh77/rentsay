# API correctness and search performance audit

The audit exercised the HTTP service and PostgreSQL/PostGIS in isolated, randomly named test schemas. Fixtures included one manager across two cities, a future management agreement, a withdrawn relationship with a later stated end date, and an LLC appearing in a tax roll. No tenant review or test account was published to the live directory.

## Reproduced and corrected

- **Address precision.** Searching for 5 Bay Street also returned an entity at 101 Elm Street. Street similarity now respects the supplied house number. Queries for Annapolis, its ZIP, or the exact rental address previously labeled the matching manager with its Frederick property. Result cards now prefer the matching location and return its relationship status.
- **Qualified addresses.** A Maryland record appeared for a fully specified Oregon address with the same street. The service parses conventional `street, city, ST ZIP` input and applies the locality constraints. A conflicting ZIP returned one landlord before the fix and zero afterward.
- **Dates and roles.** A future management agreement inflated an active portfolio count from one to two. A violation issued after a source withdrew an association appeared against the previous manager. A solely recorded owner inherited a violation and an available listing. Current portfolio counts now respect both effective boundaries; published violations and listings require documented responsibility. Historical relationships remain visible.
- **Tenant eligibility.** An LLC documented only as a recorded owner accepted a landlord review. Conversely, a profile originally classified as a recorded owner still rejected a review after staff verified an actual landlord role. The profile and submission handler share the same eligibility check and the public profile exposes its `reviewable` flag.
- **Source attribution.** Three profile sections linked to the publisher's terms instead of its data when those URLs differed. Relationships, violations and listings now expose distinct source and terms URLs.
- **Pagination and rating consistency.** A continuation cursor silently skipped into a different search; new cursors carry the original filter fingerprint. The directory returned 4.33 stars for a fixture whose profile returned 4.333333333333333; both now return 4.33.
- **Radius lookup.** The original radius-only query plan repeatedly scanned relationships while resolving nearby landlords. In a 4,000-property query-plan fixture, PostgreSQL rejected 4,607,255 candidate pairs in one join. The revised query starts from qualifying property relationships and chooses an in-radius location for each entity before rendering the page.

## Verification

The new [regressions](../internal/api/directory_regression_test.go) failed against the prior behavior and passed after the fixes. Additional controls passed for longitude/latitude filtering, missing coordinates, independent sessions, logout and expiry, and paging across an insertion and deletion. The [existing concurrency tests](../internal/api/integration_test.go) verify overlapping concurrent submissions, repeated moderation decisions, aggregate counts and rollback. The acceptance suite also passed against a real PostGIS database.

On the Windows development host, the [isolated directory benchmark](../acceptance/load_test.go) sent 100 radius requests per run against 400 seeded portfolios and 4,000 rentals with four concurrent workers. Two baseline runs measured 32.06 and 61.00 ms/op. Two corrected runs measured 2.93 and 3.89 ms/op. The baseline used the original API sources from commit `5718238` through a Go overlay. These are throughput measurements on one host. They do not provide a production latency percentile.

```sh
go test -count=3 ./internal/api
go test -count=1 ./acceptance
go test -run '^$' -bench 'BenchmarkDirectorySearch/nearby' -benchtime=100x -cpu=4 -count=2 ./acceptance
go vet ./internal/api ./cmd/api
```

Set `TEST_DATABASE_URL` to a dedicated test database with PostGIS installed. The ordinary Go suite and concurrent PostgreSQL tests ran locally. The Windows Go race build initially stopped in the native MinGW linker before it could run tests. Search cursors resume a live directory; an entity whose searchable data changes between requests can change relevance rank. Refresh from the first page when a stable comparison matters.
