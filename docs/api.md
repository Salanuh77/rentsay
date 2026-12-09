# Landlord Atlas HTTP API

Run `go run ./cmd/api` with `DATABASE_URL` after migrations. The default listener is 127.0.0.1:8787. `API_ADDR` sets the bind address. Set `PUBLIC_ORIGIN` to the frontend origin when proxying requests. In production serve HTTPS and use secure cookies (default). Only local HTTP development needs `COOKIE_SECURE=false`.

## Discovery

- `GET /api/health` checks PostgreSQL connectivity. `/api/stats` returns counts of profiles, properties, registered states and published reviews. `/api/coverage` returns source-row counts by state. Multiple programs can cover one address. `/api/categories` returns the current rating slugs.
- `GET /api/landlords?q=Main%20Street&state=MD&limit=16` searches names, aliases, addresses, cities, states and ZIP codes. Add all three of `lat`, `lon` and `radius_km` for distance filtering. The maximum radius is 1,000 km. Use a limit of 1–100. For autocomplete a client can query the same endpoint with a short debounced prefix and a small limit.
- Results include the entity kind, one associated city/state, current property count, review count and nullable mean rating. Current property counts include documented, verified and staff-approved community relationships. Exact names and addresses rank ahead of partial matches. At equal relevance, Discover orders individuals first, companies and management organizations second, housing authorities third, and other recorded roles last. Within each group, stable entity IDs determine the order. Set `group=people`, `companies`, `authorities` or `other` to browse a specific group. Supply the returned opaque `next_cursor` as `cursor` with the original filters. Reset the cursor on filter changes.
- `GET /api/landlords/{id}` returns provenance-bearing relationship rows (at most 50), published reviews (at most 20), up to 50 dated violations that overlap a documented responsibility interval and up to 50 non-expired listings on current relationships. Use `next_property_cursor` as `property_cursor`, or `next_review_cursor` as `review_cursor`, to obtain the next corresponding section. A null cursor ends that section. A property may appear in several relationship records. The public profile does not include authors' account IDs, private tenancy periods or verification files.
- Effective dates describe the source's reported interval. Observation and withdrawal timestamps describe collection history. Unknown source dates are null. Source-only recorded owners and leasing agents are searchable identities. Posting tenant reviews requires an eligible landlord, management organization or authority profile.
- `GET /api/properties?q=Grove&state=MD&limit=20` returns rental addresses, including properties with no identified landlord. Supply at least two search characters or choose a state. Limits range from 1 to 100. Use `next_cursor` for the next page.
- For a numbered street search, add `match=street`. The first page looks for a case-insensitive literal prefix and falls back to the broad address, city and ZIP query when it finds no prefix matches. A successful prefix response includes `"match":"street"`. Use `match=contains` to explicitly request broad results. Follow the returned cursor with the same filters. Nearby searches keep their distance ordering.
- `GET /api/properties/{id}` returns address, city, state, ZIP, nullable latitude/longitude, relationship sources and published property scores. Each category summary contains `category`, `average` and `count`. Each relationship identifies its landlord, role, provenance, dates and `reviewable` flag. For portfolios with more than 50 records, send the returned `next_relationship_cursor` as `relationship_cursor`. An optional `landlord_id` narrows the relationship list. Scores summarize published reviews across the property's history. The `tenant_reviews` array contains the five latest published reviews tied to that address, with the original landlord, public alias, rating, text, date, rent-again answer and any published reply. The optional landlord filter applies to these excerpts.

### Approximate search area

`GET /api/location/area` returns `{"lat":37.42,"lon":-122.09,"city":"Mountain View","state":"CA"}` for a recognized US city, or HTTP 404 when unavailable. Coordinates are rounded to two decimals. The API looks up the request's trusted network peer in a local monthly database. The route accepts no address or IP parameter, sets no cookie, and disables response caching. [DB-IP City Lite](https://db-ip.com/db/download/ip-to-city-lite)

### NYC individual and corporate owner registrations

The worker joins NYC's explicitly typed `IndividualOwner` and `CorporateOwner` contacts to current multiple-dwelling registrations by registration ID. The corporate query requests only registration ID, contact ID, type and corporation name. The address belongs to the registered building. Each profile identifies a published registration contact. Different registrations can produce distinct profiles with the same displayed name. A change of name on a reused contact ID creates a new identity, preserving the original review subject. Corporate records use LLC or corporation when the published name has an explicit corresponding suffix, and recorded owner for other legal forms. Agents, officers, lessees, shareholders and site managers have separate contact roles and are excluded. [HPD registration program](https://www.nyc.gov/site/hpd/about/open-data.page) · [Registration contacts](https://data.cityofnewyork.us/d/feu5-w2e2) · [Registered buildings](https://data.cityofnewyork.us/d/tesw-yqqr) · [City data terms](https://data.cityofnewyork.us/stories/s/Terms-of-Use/k9k7-3cje)

NYC profiles use a parcel location when the registration's borough, block and lot match an official PLUTO record with valid WGS84 coordinates. Property and portfolio responses label these points `coordinate_precision: "tax_lot"` and expose `coordinate_source_url` for the source coordinates. Locations with an unknown parcel or conflicting points have null coordinates. [NYC Department of City Planning PLUTO](https://data.cityofnewyork.us/d/64uk-42ks)

Run `go run ./cmd/import-nyc-owners` to force the two owner refreshes and a batch of parcel coordinates. Use `-if-due` to honor the scheduler's daily freshness check, or `-coordinates-only` to process the next parcel batch. The worker checks hourly, imports a complete snapshot per owner type at most once a day, and processes up to 6,000 new or changed tax lots per run. Previously checked parcels retain their version checkpoint. A change to either city dataset during acquisition rejects the partial ownership snapshot. Disappearing relationships retain their withdrawal timestamps. Published review subjects remain addressable.

The existing Compose worker picks up both roles when deployed with the new backend image. To verify the rollout, query `sources` for `NY/nyc-hpd-individual-owners` and `NY/nyc-hpd-corporate-owners` and check their distinct imported counts and last-success times. Confirm that a public property profile shows its registered building address, dated owner relationship and source link. Progress of parcel matching is recorded by status in `nyc_hpd_parcels`. On GKE the same importer runs in the hourly CronJob. [Operations](gke.md)

### Property photographs

Property details, property search results and landlord portfolio rows include a `photos` array with up to six current images. Each entry contains `id`, `url`, `caption`, `attribution`, `source_url` (the publisher's file page), `address_evidence_url` (the evidence identifying this building), `license` and `license_url`. Display the creator's attribution and link both the publisher's page and license alongside the image. An empty array means the directory has no matched photograph for the property.

`GET /api/properties?has_photo=1&limit=12` lists photographed properties in stable property ID order. The gallery also accepts `q`, `state` and `cursor`.

The worker compares the complete street address, city and state, plus ZIP and stable property identity when supplied. A unique address match is required. The API compares the property's current address again before returning a picture. A complete publisher refresh withdraws removed images. If a source is unavailable, the worker records the error and retries in 30 minutes. Once all reviewed photos match, it refreshes every 24 hours. When address imports are still pending, it retries hourly.

To refresh from the configured publishers immediately, run `go run ./cmd/import-property-photos` with `DATABASE_URL` set to a database where migrations and worker grants have been applied. The deployed container includes the same command as `import-property-photos`. The importer and long-running worker share per-publisher database leases, so an overlapping invocation skips an in-progress import.

## Tenant contributions

Use `GET /api/auth/options` to discover the enabled `google` and `email_verification` options. Password login and registration accept `handle` and `password`. Handles are case-insensitive, 3–30 ASCII letters, digits or underscores. Passwords are 12–72 UTF-8 bytes. When email verification is enabled, registration also requires a private `email`. It creates the session and queues a confirmation email in one transaction. Existing handle-only accounts retain their access.

`POST /api/auth/register`, `POST /api/auth/login` and `GET /api/auth/me` return the account's `handle`, nullable private `email`, `email_verified`, `verification_required` and `google_linked`. Public reviews expose only the handle. Browser sessions use an HTTP-only SameSite=Lax cookie, expire in 30 days, and can be revoked via `POST /api/auth/logout`. New accounts requiring verification receive HTTP 403 for authenticated contributions until confirmation succeeds.

A signed-in account can add or resend an unverified email through `POST /api/auth/email/request` with `{"email":"tenant@example.org"}`. HTTP 202 means the worker has a durable delivery request. Each request replaces the previous link. On the confirmation page, submit the fragment token to `POST /api/auth/email/verify` with `{"token":"…"}` while signed in to the same account. Tokens expire in 24 hours and can be used once. Confirmation signs the current browser into a new session and expires sessions issued before verification.

For Google sign-in, navigate to `GET /api/auth/google/start`. The server exchanges the authorization code using PKCE and validates the signed Google ID token, issuer, audience, nonce and expiry. The Google subject identifies the account. A new Google account receives a random public handle. For Gmail and Google Workspace addresses, a verified Google claim establishes mailbox ownership. Other addresses can confirm through the site's email flow. Signed-in password users can connect Google to their current profile via `/api/auth/google/start?link=1` within 15 minutes of signing in. Successful linking preserves the original handle, contributions and reviews. Callback redirects stay on `/account`.

Submit JSON to `POST /api/landlords/{id}/reviews` with a signed-in session.

```json
{"property_id":42,"start_month":"2024-09","end_month":"2025-08","rating":4,"body":"Routine repairs were usually finished within a week.","would_rent_again":true,"scores":{"maintenance":4,"privacy":5},"property_scores":{"plumbing":3,"noise":4}}
```

The optional `property_id` must have a reviewable relationship overlapping the tenancy months. Reviewable relationships include eligible, staff-approved community claims. Start/end are private month values, including for current tenancies. The overall score and each supplied category score are integers from 1 to 5. Text is 30–3,000 characters. One tenant can review a landlord once per non-overlapping period. A successful submission returns HTTP 201 with `id` and `status: pending`.

`GET /api/property-categories` returns the eight optional property dimensions in an `items` array. They are `accessibility`, `common_areas`, `condition`, `heating_cooling`, `noise`, `pests`, `plumbing` and `safety`. Send them in `property_scores` with a property ID. The separate `scores` object contains landlord ratings from `GET /api/categories`. Publication adds each supplied property dimension to its average and count. Retraction removes it. The review remains with its original landlord when the property changes hands.

For `POST /api/requests`, supply `kind`, `details` (10–2,000 characters), plus a `review_id` for a report or dispute or `landlord_id` for a correction. Earlier clients may send `kind: profile` with freeform details. Requests enter a private staff queue.

Verified representatives can `POST /api/reviews/{id}/response` with a `body` of 10–2,000 characters. Each published review can have one representative response. The response becomes visible after staff publication.

## Adding landlords, rentals and relationships

Send a signed-in JSON `POST /api/submissions` to propose a landlord, a property, or an association between them.

```json
{"landlord_id":17,"address":"310 Example Street","city":"Baltimore","state":"MD","zip":"21201","role":"manager","source_url":"https://example.org/public-register","details":"The register lists this management company for the building."}
```

- Identify a landlord by `landlord_id` or supply a public `name` (1–200 characters) and `kind`. Supported kinds are `individual`, `corporation`, `LLC`, `housing authority`, `management organization`, `recorded owner` and `leasing agent`.
- Identify a property by `property_id` or supply `address` (1–200 characters), `city` (1–100), a two-letter state and a five-digit ZIP or ZIP+4.
- With both a landlord and property, choose `owner`, `manager`, `housing authority`, `leasing agent`, `recorded owner` or `landlord` as the role. Omit the role on a property-only submission. A standalone landlord may omit the role.
- A public HTTPS `source_url` (up to 1,800 characters) and private moderation `details` (up to 2,000) are optional. Accounts may submit 15 distinct proposals in a rolling 24-hour period.
- The first request returns HTTP 201 with `{"id":27,"status":"pending"}`. A normalized repeat from the same account returns HTTP 200 with the original ID and current status. Pending and rejected proposals stay private. After approval, `GET /api/submissions/{id}` exposes the public source URL, resolved entity IDs, role, decision date and community attribution. Staff retain the submitting account and private notes. Approved links remain labeled `submitted` on public portfolios.

## Staff

Staff routes require `Authorization: Bearer <MODERATOR_TOKEN>`. Set a strong private token on the API host. Leaving it unset disables staff access. Keep it out of client bundles.

- `GET /api/admin/queue` returns up to 50 pending reviews, responses and open requests each, ordered by ID. Use `?after=<id>` with the last ID from the relevant list to page that list.
- `PATCH /api/admin/reviews/{id}` and `PATCH /api/admin/responses/{review_id}` accept `{"status":"published","reason":"Eligibility checked"}`. Use `rejected` to withhold or retract a submission.
- `PATCH /api/admin/requests/{id}` accepts `resolved` or `declined` with a written reason. Record the actual correction before resolving its case. Repeating an identical moderation decision preserves rating totals and audit history.
- `GET /api/admin/submissions?after=27` returns up to 50 pending proposals in ascending ID order, including the contributor's handle and private notes. Omit `after` on the first page.
- `PATCH /api/admin/submissions/{id}` takes `{"status":"approved","reason":"Matched the rental register.","landlord_id":17}` or a `rejected` status with a reason (3–1,000 characters). Staff may resolve submitted entities to specific existing `landlord_id` and `property_id` values. A matching landlord name returns HTTP 409 until a moderator chooses its ID or confirms a distinct identity using `"confirm_distinct":true`. A unique exact address matches its existing property. An ambiguous address requires a property ID. Successful decisions return `id`, `status` and nullable `landlord_id`, `property_id` and `relationship_id`. Identical retries preserve the original records and audit entry. Conflicting decisions return HTTP 409.

## Local advertising

`POST /api/sponsorship-inquiries` accepts the business name, contact email and target state, plus optional city, website and note. It returns a receipt. `GET /api/sponsorships?state=MD&city=Baltimore` returns an empty list or one eligible sponsored placement, with its referral path. `GET /api/sponsorships/{id}/visit` redirects to the approved business website while its campaign is active. Staff-only endpoints under `/api/admin/sponsorship-inquiries` and `/api/admin/sponsorships` support lead lookup, recording payment and stopping a placement. [Sponsorship workflow](sponsorships.md)

## Error handling

Errors have an `error` string. Invalid request shapes or filters return 400, missing sessions 401, forbidden actions 403, unavailable records 404, duplicates 409, oversized JSON 413, wrong media types 415, inconsistent record references 422 and throttled submissions 429. Send JSON with `Content-Type: application/json`. Browser writes require the configured origin.

Rate limits use stored digests of the immediate peer address or account ID. For an ingress that replaces incoming forwarding headers, configure the API with narrowly scoped, comma-separated `TRUSTED_PROXY_CIDRS` for the immediate proxy and any trusted hops. Enable `TRUST_EDGE_XFF=true` on the Next server only behind that ingress. The API then walks the forwarding chain from its trusted end to the first untrusted client address. Both settings default to disabled.

## Supporting documents and identity corrections

- The author can submit one redacted PDF, up to 5 MiB, to `POST /api/reviews/{id}/evidence` using `Content-Type: application/pdf` and the file bytes as the body. Configure the private S3 bucket on the API host. Staff retrieve it through `GET /api/admin/evidence/{id}` and mark the outcome through `PATCH /api/admin/evidence/{id}` with `verified` and `reason`. The public review contains a boolean verification indicator.
- Staff retrieve similar names via `GET /api/admin/landlords/{id}/candidates`. `POST /api/admin/identities` accepts `left_id`, `right_id`, `action` (merge or split), `reason` and a public `evidence_url`. `GET /api/landlords/{id}/linked` exposes the confirmed related profiles. Underlying review subjects keep their original IDs.
- `POST /api/admin/representatives` accepts `account_id`, `landlord_id`, `approved` and `reason` to record authority to respond. `POST /api/admin/relationships` takes an open `request_id`, public `source_title`, HTTPS `source_url`, `role`, `reason` and optional ISO effective dates. Specify existing `landlord_id` / `property_id`, or provide the public entity `name` / `kind` and rental `address` / `city` / `state` / `zip` to create them. Use `replaces` to identify a relationship being corrected.

Landlord portfolios expose two paginated albums. `GET /api/landlords/{id}/photos` returns licensed photographs from all publicly documented or moderator-approved properties, including those beyond the first profile page. Each item contains `id`, `property_id`, the property's address, city, state and ZIP, `url`, `caption`, `attribution`, `license`, `license_url`, `source_url` and the address-specific `address_evidence_url`. Withdrawn photos and images whose verified address ceased to match the property are excluded.

`GET /api/landlords/{id}/mapped-properties` returns distinct properties with recorded US coordinates, which the client can present separately as aerial or street-level map views. Its items include `property_id`, the full address, `lat`, `lon`, `coordinate_precision` and a nullable `coordinate_source_url`. Both endpoints include `landlord_id`, `landlord_name`, `items` and a nullable `next_cursor`. An existing profile without matching photographs returns an empty list. Missing profiles return HTTP 404.

Each row includes its relationship role, status, source title and link, verification and effective/withdrawal dates. The representative relationship prefers a current role and preserves historical roles on formerly associated properties. Properties with only future or unapproved submissions do not appear. Send `scope=all`, `current` or `historical` and `limit=1..100` (default 24), then pass the returned cursor with the same landlord, album and scope. Multiple photos from a property appear once each even if the landlord has multiple relationships there.

Property search accepts `lat`, `lon` and `radius_km` together, including when there is no text query or state. The radius must be positive and at most 1,000 km. Geographic searches return nearest properties first, with `distance_km` measured on the geographic sphere, and property ID settles ties. The opaque nearby cursor is scoped to the coordinates, radius, state, text and photo filter. The `has_photo=1` filter also works within the radius. Property cards include `lat`, `lon` and nullable `album_landlord_id`. The album link selects a currently documented or verified role at a property with an exact-address photo.

Landlord search results can show one exact-address licensed photo from the landlord’s public portfolio. A pictured row includes `photo_property` with the property ID, address, city, state, ZIP, role, current/historical status and a one-item `photos` array containing the same credit, license and evidence fields as the full album. Its `album_url` leads to that landlord’s album. These fields are null on rows without a qualifying photo. An explicit geography limits the preview to that area. Send `has_photo=1` to browse pictured landlords, including in a radius or entity group. Ranking and keyset pagination apply to those eligible landlords.

Each landlord search row also returns a nullable `representative_property` with an address on a current documented or verified owner, landlord, manager, housing authority or recorded-owner relationship. The selection respects the requested geography and prefers the current property used by the licensed photo preview. For other rows it prefers a recorded location or an official NYC parcel ID over an equally relevant address alone. The object includes property `id`, `address`, `city`, `state`, `zip`, `role`, `verification`, `relationship_status`, `source_title` and `source_url`. A usable mapped point adds `lat`, `lon`, `coordinate_precision` and an optional `coordinate_source_url`. An available ten-digit NYC parcel identifier is returned as `nyc_bbl`, including before PLUTO has verified coordinates. Addresses can have null coordinates. Search resolves all rows locally from the published portfolio. The existing PLUTO worker handles NYC coordinate refreshes in bounded batches.

## Rental application search

`GET /api/rentals?state=MA&city=Boston&kind=first&limit=24&offset=0` returns `items`, the matching listing count `total` and a nullable `next_offset`. Each listing is one source application at one address. A lottery covering several buildings can share one publisher link. Counts describe listings, never vacant units.

All filters are optional. Use a two-letter state code, a literal case-insensitive substring of a city or town (up to 100 characters), and `first`, `lottery` or `waitlist`. The default limit is 24, with a maximum of 100. The offset starts at zero. First-come listings appear before lotteries, followed by waitlists. Within a group, earlier deadlines come first, then newer listing dates, then the source-qualified ID.

Each item has `id`, `kind`, `address`, `city`, `state`, `source_title`, publisher `url`, `checked_at`, nullable `listed_on` and `deadline`, nullable `income_restricted`, and `units` containing bedroom counts, monthly USD cents and area median income percentages where reported. Zero bedrooms means studio. A missing price is unknown. When an address has no unique match, `property_id` is null and `landlords` is empty. Matched profiles provide public IDs, names and documented roles. The application publisher determines eligibility and availability.
