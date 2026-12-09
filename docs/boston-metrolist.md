# City of Boston rental opportunities

RentSay uses the same public City of Boston JSON feed as Metrolist's housing search. Each listing carries the City's income restriction flag. **First come, first served** goes to the first eligible applicant. **Lottery** indicates an application and selection process. **Waitlist** records interest in future openings. Monthly prices are advertised amounts for a bedroom and income category. Applicants should verify availability, qualifications, deadlines and costs with the official listing. [City program guide](https://www.boston.gov/metrolist) · [Official search](https://www.boston.gov/metrolist/search) · [Public JSON feed](https://www.boston.gov/metrolist/api/v1/developments)

The City's digital service terms address using City information in third-party applications. Keep the City source and direct listing link visible, use independent text and visual design, omit the seal and avoid suggesting City endorsement. Contact the City before heavy API use. The importer reads only the dated rental application facts, excluding contact details, narrative copy, pictures and claimed inventory counts. [Boston digital service terms, “User-generated content created from City information”](https://www.boston.gov/government/cabinets/innovation-and-technology/terms-use-and-privacy-policy-city-boston-digital)

## Publication and refresh

Apply migrations 030 and 031 and the worker grants. The first worker checks immediately. The next successful update is due six hours later, with a fifteen-minute polling interval. A failed feed request preserves the last complete publication and schedules a retry after an hour. Each successful snapshot replaces its predecessor in one transaction. A row lock prevents concurrent manual and scheduled refreshes.

Current rental records qualify with a supported application method, a valid City listing slug, an explicit income restriction flag and a monthly unit group. A directory link requires a unique Massachusetts street and city match. Matching normalizes case, spacing, trailing punctuation and selected street suffixes. It keeps house numbers, ranges, directions and unit qualifiers. New duplicates, property removal and address edits detach affected links while preserving the original application. Repeated identical projected source IDs collapse to one row. Conflicting versions fail the refresh.

The public view hides future records, expired application periods and all observations older than 30 hours. Dates follow Boston local time. A null deadline means the City provided no deadline. A null monthly price means the amount was unavailable. The API never translates an advertised group into an available-unit count.

After deploying migrations and database grants, run a manual reconciliation when needed.

```sh
docker compose -f compose.yaml -f deploy/compose.gcp.yaml run --rm --no-deps worker import-metrolist
```

Local development uses `go run ./cmd/import-metrolist` with `DATABASE_URL` set to the primary. The HTTP importer accepts a single bounded JSON response up to 8 MiB and 5,000 rows.

## Public interface

`GET /api/metrolist` returns up to 150 groups under `items`. Supply `limit` and pass `next_cursor` as `cursor` to continue. Each group includes the publisher address, city, state, nullable property `id`, `landlords` and `metrolist_opportunities`. Each unmatched or ambiguous application keeps its own group with a null property ID and an empty landlord list. Current documented or verified roles from enabled sources include directory ID, name and role. Link each ID to `/landlords/{id}`.

Property detail and search expose opportunities linked to their address. Each entry contains an official ID, application method (`first`, `lottery` or `waitlist`), direct City URL, listing date, optional deadline, observation timestamp, `income_restricted` flag and unit groups. Groups carry bedroom count, advertised monthly rent in US cents and area median income percentage.

## Browser verification

Run `node web/scripts/verify-boston-metrolist.mjs` to capture the public search response in Chrome and check that each current application has a rendered City link. Pass the API origin as the first argument, for example `node web/scripts/verify-boston-metrolist.mjs http://127.0.0.1:8787`, to compare every directory page to the publisher. The script records only counts. Run it after a successful refresh so both sides use the same publication.

On December 9, 2026, Chrome observed 118 City records. Seventeen were sales and one rental appeared twice. All 100 distinct rental applications matched the local API, including 14 first-come offers, five lotteries and 81 waitlists with 221 advertised unit groups across 43 municipalities. Nine applications linked to unique local addresses with ten documented roles. The remaining 91 appeared as standalone applications. [Example City listing at 860 Harrison Avenue](https://www.boston.gov/metrolist/search/housing/35eight-sixty/?type=rent&assignment=first)

## Other Massachusetts sources

The state directs renters to Housing Navigator Massachusetts. Its public terms refer readers to the organization for full intellectual property and use conditions. Its Data Exchange Network offers controlled partner access. Commercial republication permission remains unverified. [Partner data access](https://housingnavigatorma.org/our-services/data-exchange-network/) [State guide](https://www.mass.gov/info-details/private-affordable-housing-income-restricted-rental-housing) · [Housing Navigator terms](https://housingnavigatorma.org/terms-of-service/)

Somerville requires prior written consent for commercial republication. Cambridge accepts a common application to a citywide pool, with referrals when individual units become available. [Somerville terms](https://www.somervillema.gov/disclaimer) · [Cambridge Rental Applicant Pool](https://www.cambridgema.gov/cdd/housing/forapplicants/rentalapplicantpool)
