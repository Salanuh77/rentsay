# Authorized partner rental listings

The GraphQL importer is available for a publisher that explicitly authorizes RentSay to store and display its rental listings. No commercial inventory provider or credentials ship with RentSay. Development and CI use a local mock TLS publisher.

## Publisher contract

The partner supplies the endpoint, bearer token, public attribution URL, public reuse terms, display expiration, allowed listing hostname, geographic scope and permitted optional fields. If a contract reference is private, provide a separate public terms page suitable for linking. Configure a separate ID for each state, endpoint and permission agreement. Keep the token in the deployment’s secret store.

Every request uses the named GraphQL operation `RentSayListingChanges`. It calls `rentalListingChanges(after: $after, state: $state, first: $first)` with an opaque nullable string cursor, a state code and a limit of 100. Return a connection with `nodes` and `pageInfo { endCursor hasNextPage }`. Each nonempty page must return a new durable checkpoint that can resume a later pull, including a page with `hasNextPage: false`. Empty terminal pages may repeat or omit the checkpoint. The source must preserve event order, issue increasing `updatedAt` values for revisions and send withdrawals explicitly.

Each active node has `id`, `updatedAt` (RFC 3339), `status: ACTIVE`, `propertyKey`, `unitId`, `listingUrl` and `expiresOn` (ISO date). A withdrawal uses the same listing ID, a newer revision and `status: WITHDRAWN`. Negotiate a crosswalk to RentSay’s accepted property keys before enabling the feed. The importer matches keys within the approved state. Unit IDs are stable within a property and source. An existing listing ID stays attached to its original unit. A public listing URL must be HTTPS on the approved host and contain no embedded credentials, query or fragment.

Optional permissions are `unit_label` for the public `unitLabel`, `layout` for `bedrooms` and `bathrooms`, and `monthly_rent` for `monthlyRentCents` and `currency`. Rent is an integer number of US cents per month with `currency: USD`. Zero bedrooms means a studio. A missing field stays unknown. The importer omits unauthorized fields from the GraphQL query and discards unexpected optional values. Do not supply tenant, applicant or broker contact data.

## Operation and recovery

Set `PARTNER_LISTINGS_AUTHORIZED=true` only after confirming the rights agreement. The same prefix applies to these environment values.

- `ID`, `STATE`, `TITLE`, `SOURCE_URL` and `TERMS_URL` identify the publisher and state scope.
- `ENDPOINT`, `TOKEN` and `PUBLIC_HOST` configure the authorized HTTPS service and approved outbound listing hostname.
- `DISPLAY_UNTIL` sets the agreed RFC 3339 timestamp. `FIELDS` is a comma-separated list of optional permission names. An empty list publishes only the basic listing record.

Run `import-partner-listings -pages 10` as the ingestion worker or run `go run ./cmd/import-partner-listings -pages 10` from a checkout. A successful page commits listing revisions, unit changes and the checkpoint in the same transaction. A GraphQL error, bad record, unexpected unit change or unknown property leaves the failing page pending. Correct the source or crosswalk, then repeat the command. Earlier completed pages remain committed. Source-scoped revision timestamps prevent older events from reviving withdrawn records. Simultaneous pulls compare their checkpoint under lock. Schedule this command only for an authorized publisher.

The REST and GraphQL readers use the same database view. Expired agreements, expired partner listings and withdrawn records disappear from public reads. Narrowing an agreement’s field list masks and clears disallowed stored unit metadata when the operator reruns the importer. Set `PARTNER_LISTINGS_STATE` and `PARTNER_LISTINGS_ID`, then run `import-partner-listings -revoke` to remove that agreement’s imported inventory and disable future pulls. A subsequent authorization uses a new agreement ID and publisher replay.

## Publisher status

On December 8, 2026 the public coverage API reported imported HUD public housing buildings, developments, Low-Income Housing Tax Credit, assisted multifamily and insured multifamily records, along with USDA Rural Development project records. New York City HPD owner registrations, Boston apartment assessments and Minneapolis rental licenses and housing violations also had dated imports. These publishers document rental programs, relationships or inspections. Current inventory and prices need separate source authorization. [Washington coverage](https://rentsay.com/api/coverage/WA) · [New York coverage](https://rentsay.com/api/coverage/NY) · [Massachusetts coverage](https://rentsay.com/api/coverage/MA) · [Minnesota coverage](https://rentsay.com/api/coverage/MN)

The GraphQL partner feed and the local licensed JSON Lines importer are conditional integrations. No commercial listings contract, live partner endpoint or active partner inventory was supplied for this release. Regional portals marked for research retain that status until a publisher-specific mapping and rights review are complete. [Public source registry](source-registry.md) · [Regional research inventory](../registry/regional/README.md)
