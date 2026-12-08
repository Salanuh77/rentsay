# Landlord Atlas HTTP API

Run `go run ./cmd/api` with `DATABASE_URL` after migrations. The default listener is 127.0.0.1:8787. `API_ADDR` sets the bind address. Set `PUBLIC_ORIGIN` to the frontend origin when proxying requests. In production serve HTTPS and use secure cookies (default). Only local HTTP development needs `COOKIE_SECURE=false`.

## Discovery

- `GET /api/health` checks PostgreSQL connectivity. `/api/stats` returns counts of profiles, properties, registered states and published reviews. `/api/coverage` returns source-row counts by state. Multiple programs can cover one address. `/api/categories` returns the current rating slugs.
- `GET /api/landlords?q=Main%20Street&state=MD&limit=16` searches names, aliases, addresses, cities, states and ZIP codes. Add all three of `lat`, `lon` and `radius_km` for distance filtering. The maximum radius is 1,000 km. Use a limit of 1–100. For autocomplete a client can query the same endpoint with a short debounced prefix and a small limit.
- Results include the entity kind, one associated city/state, current documented property count, review count and nullable mean rating. Exact names rank first, then name substrings, address/location matches and fuzzy matches. Equal ranks sort by stable entity ID. Supply the returned opaque `next_cursor` as `cursor` with the original filters. Reset the cursor on filter changes.
- `GET /api/landlords/{id}` returns provenance-bearing relationship rows (at most 50), published reviews (at most 20), up to 50 dated violations that overlap a documented responsibility interval and up to 50 non-expired listings on current relationships. Use `next_property_cursor` as `property_cursor`, or `next_review_cursor` as `review_cursor`, to obtain the next corresponding section. A null cursor ends that section. A property may appear in several relationship records. The public profile does not include authors' account IDs, private tenancy periods or verification files.
- Effective dates describe the source's reported interval. Observation and withdrawal timestamps describe collection history. Unknown source dates are null. Source-only recorded owners and leasing agents are searchable identities. Posting tenant reviews requires an eligible landlord, management organization or authority profile.

## Tenant contributions

Authenticate using JSON POST requests to `/api/auth/register` and `/api/auth/login`, both taking `handle` and `password`. Handles are case-insensitive, 3–30 ASCII letters, digits or underscores. Passwords are 12–72 UTF-8 bytes. The server returns the public handle and an HTTP-only SameSite=Lax session cookie. Sessions expire in 30 days. Use `GET /api/auth/me` and `POST /api/auth/logout` for session state and revocation.

Submit JSON to `POST /api/landlords/{id}/reviews` with a signed-in session.

```json
{"start_month":"2024-09","end_month":"2025-08","rating":4,"body":"Routine repairs were usually finished within a week.","would_rent_again":true,"scores":{"maintenance":4,"privacy":5}}
```

The optional `property_id` must have a documented relationship overlapping the tenancy months. Start/end are private month values, including for current tenancies. The overall score and each supplied category score are integers from 1 to 5. Text is 30–3,000 characters. One tenant can review a landlord once per non-overlapping period. A successful submission returns HTTP 201 with `id` and `status: pending`. Only publication includes the review in public counts.

For `POST /api/requests`, supply `kind`, `details` (10–2,000 characters), plus a `review_id` for a report or dispute or `landlord_id` for a correction. Use `kind: profile` to propose an unindexed landlord, giving the public name, jurisdiction, role and supporting source in the details. Requests enter a private staff queue.

Verified representatives can `POST /api/reviews/{id}/response` with a `body` of 10–2,000 characters. Each published review can have one representative response. The response becomes visible after staff publication.

## Staff

Staff routes require `Authorization: Bearer <MODERATOR_TOKEN>`. Set a strong private token on the API host. Leaving it unset disables staff access. Keep it out of client bundles.

- `GET /api/admin/queue` returns up to 50 pending reviews, responses and open requests each, ordered by ID. Use `?after=<id>` with the last ID from the relevant list to page that list.
- `PATCH /api/admin/reviews/{id}` and `PATCH /api/admin/responses/{review_id}` accept `{"status":"published","reason":"Eligibility checked"}`. Use `rejected` to withhold or retract a submission.
- `PATCH /api/admin/requests/{id}` accepts `resolved` or `declined` with a written reason. Record the actual correction before resolving its case. Repeating an identical moderation decision preserves rating totals and audit history.

## Error handling

Errors have an `error` string. Invalid request shapes or filters return 400, missing sessions 401, forbidden actions 403, unavailable records 404, duplicates 409, oversized JSON 413, wrong media types 415, inconsistent record references 422 and throttled submissions 429. Send JSON with `Content-Type: application/json`. Browser writes require the configured origin.

Rate limits use stored digests of the immediate peer address or account ID. For an ingress that replaces incoming forwarding headers, configure the API with narrowly scoped, comma-separated `TRUSTED_PROXY_CIDRS` for the immediate proxy and any trusted hops. Enable `TRUST_EDGE_XFF=true` on the Next server only behind that ingress. The API then walks the forwarding chain from its trusted end to the first untrusted client address. Both settings default to disabled.

## Supporting documents and identity corrections

- The author can submit one redacted PDF, up to 5 MiB, to `POST /api/reviews/{id}/evidence` using `Content-Type: application/pdf` and the file bytes as the body. Configure the private S3 bucket on the API host. Staff retrieve it through `GET /api/admin/evidence/{id}` and mark the outcome through `PATCH /api/admin/evidence/{id}` with `verified` and `reason`. The public review contains a boolean verification indicator.
- Staff retrieve similar names via `GET /api/admin/landlords/{id}/candidates`. `POST /api/admin/identities` accepts `left_id`, `right_id`, `action` (merge or split), `reason` and a public `evidence_url`. `GET /api/landlords/{id}/linked` exposes the confirmed related profiles. Underlying review subjects keep their original IDs.
- `POST /api/admin/representatives` accepts `account_id`, `landlord_id`, `approved` and `reason` to record authority to respond. `POST /api/admin/relationships` takes an open `request_id`, public `source_title`, HTTPS `source_url`, `role`, `reason` and optional ISO effective dates. Specify existing `landlord_id` / `property_id`, or provide the public entity `name` / `kind` and rental `address` / `city` / `state` / `zip` to create them. Use `replaces` to identify a relationship being corrected.
