# City of Boston rental opportunities

RentSay uses the same public City of Boston JSON feed as Metrolist's housing search. A listing describes how to apply for income-restricted housing. **First come, first served** goes to the first eligible applicant. **Lottery** indicates an application and selection process. **Waitlist** records interest in future openings. Monthly prices are advertised amounts for a bedroom and income category. Applicants should verify availability, qualifications, deadlines and costs with the official listing. [City program guide](https://www.boston.gov/metrolist) · [Official search](https://www.boston.gov/metrolist/search) · [Public JSON feed](https://www.boston.gov/metrolist/api/v1/developments)

The City's digital service terms address using City information in third-party applications. Keep the City source and direct listing link visible, use independent text and visual design, omit the seal and avoid suggesting City endorsement. Contact the City before heavy API use. The importer reads only the dated rental application facts, excluding contact details, narrative copy, pictures and claimed inventory counts. [Boston digital service terms, “User-generated content created from City information”](https://www.boston.gov/government/cabinets/innovation-and-technology/terms-use-and-privacy-policy-city-boston-digital)

## Publication and refresh

Migration 030 and the worker grants enable a single scheduled refresh across worker replicas. The first worker checks immediately. The next successful update is due six hours later, with a fifteen-minute polling interval. A failed feed request preserves the last complete publication and schedules a retry after an hour. Each successful snapshot replaces its predecessor in one transaction. A row lock prevents concurrent manual and scheduled refreshes.

Only explicitly income-restricted rental records with supported application methods, a valid City listing slug and a monthly unit group qualify. The entire street and city must resolve to exactly one Massachusetts property. Matching normalizes case, spacing, trailing punctuation and selected street suffixes. It keeps house numbers, ranges, directions and unit qualifiers. New duplicate addresses and property edits invalidate affected links at query time. Repeated identical projected source IDs collapse to one row. Conflicting versions fail the refresh.

The public view hides future records, expired application periods and all observations older than 30 hours. Dates follow Boston local time. A null deadline means the City provided no deadline. A null monthly price means the amount was unavailable. The API never translates an advertised group into an available-unit count.

After deploying migrations and database grants, run a manual reconciliation when needed.

```sh
docker compose -f compose.yaml -f deploy/compose.gcp.yaml run --rm --no-deps worker import-metrolist
```

Local development uses `go run ./cmd/import-metrolist` with `DATABASE_URL` set to the primary. The HTTP importer accepts a single bounded JSON response up to 8 MiB and 5,000 rows.

## Public interface

`GET /api/metrolist` returns up to 150 matched Massachusetts property records under `items`, with first-come offers first. Each includes `id`, `address`, `city`, `state` and `metrolist_opportunities`. The property detail and property search APIs expose the same opportunities array. Each entry contains an official record ID, application method (`first`, `lottery` or `waitlist`), direct City URL, listing date, optional deadline, observation timestamp and unit groups. Each group carries bedroom count, advertised monthly rent in US cents and area median income percentage.

On December 9, 2026, the official feed returned 118 records including sales. After filtering and deduplication, 93 candidate postings reached the address and date checks. Nine matched the local rental catalog, with four first-come offers and five waitlists. The count depends on both current source listings and the local rental directory. [Example City listing at 860 Harrison Avenue](https://www.boston.gov/metrolist/search/housing/35eight-sixty/?type=rent&assignment=first)
