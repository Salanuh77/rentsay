# HTTP contract for Landlord Atlas

JSON, lowercase snake_case, base /api. Public reads are anonymous. Send JSON mutations same-origin with an HTTP-only session cookie. Errors use {"error":"message"}.

`GET /api/coverage/{state}` returns `state`, `directory_sources` and `research_sources`. Directory sources report publisher and indexed row counts and the latest successful import. Research candidates expose locality, purpose, reuse status, source links and the date checked.

- GET /api/health; GET /api/stats -> {landlords,properties,states,reviews}; GET /api/coverage -> {items:[{state,datasets,upstream_records,indexed_records,refreshed}]}.
- GET /api/landlords?q=&state=&cursor=&limit=&lat=&lon=&radius_km= -> {items:[{id,name,kind,rating,review_count,property_count,city,state}],next_cursor}. Nullable rating; address, city, ZIP and name searches; optional geo search.
- Directory results carry a nullable `representative_property` from the landlord's current documented or approved rental relationships. Property identity, address and optional location travel in the list response. A nullable `photo_property` carries a specifically matched image with credit, license and address evidence. `album_url` points to the subject's photo album. See the [directory and album contract](../../../docs/api.md).
- GET /api/landlords/{id} -> {id,name,kind,rating,review_count,properties:[{id,address,city,state,zip,lat,lon,role,verification,confidence,source_url,source_title,observed_at,withdrawn_at,effective_from,effective_to}],reviews:[{id,handle,rating,body,would_rent_again,created_at,scores,verified,response}],violations,listings}. Paginate oversized portfolios and reviews via details documented by API lane.
- GET /api/categories -> {items:[string]}. POST /api/auth/register and /api/auth/login {handle,password} -> {handle}. GET /api/auth/me -> {handle} or 401. POST /api/auth/logout {}.
- POST /api/landlords/{id}/reviews {property_id?:number,start_month:"YYYY-MM",end_month:"YYYY-MM",rating:1..5,body:string(30..3000),would_rent_again:boolean,scores:{category:1..5}} -> 201 {id,status:"pending"}. Never return private tenancy period or auth identifiers publicly.
- POST /api/requests {kind:"profile"|"report"|"correction"|"dispute",details,landlord_id?,review_id?}. POST /api/reviews/{id}/response {body}. Staff use Bearer MODERATOR_TOKEN with PATCH /api/admin/reviews/{id} {status:"published"|"rejected",reason}. Extend staff endpoints for responses and case resolution.
- Authenticated private evidence goes through optional private object storage. Source-only ownership and management are separate roles. Published reviews stay with their originally reviewed landlord.

Authenticated directory submissions, property search and property-category rating endpoints use the [API reference](../../../docs/api.md). Approved community assertions preserve their submitted provenance; public property scores aggregate published reviews associated with that property.

Building search accepts an optional `match=street` for numbered address prefixes and `match=contains` for a broad address, city and ZIP search. An empty prefix lookup falls back automatically. Pass the opaque `next_cursor` back with the same query and filters.

`GET /api/properties/{id}` includes `amenity_facts` with category, detail, source_title, source_url and observed_at. The separate scores array reflects only published property ratings. `GET /api/property-categories` includes laundry, parking, elevators, internet and accessibility. On `GET /api/landlords/{id}` each published review includes a nullable property with id, address, city, state and zip. Tenant months remain private. See [amenity sources](../../../docs/property-amenities.md).

The [Census boundary interface](../../../docs/census-geographies.md) exposes published layer records, name and GEOID search, individual GeoJSON features, and current point-in-polygon memberships at `GET /api/properties/{id}/geographies`. Each match identifies its independent geometry layer, dataset, GEOID, vintage and publisher.

Property and landlord responses include current authorized listings with nullable `unit_label`, `bedrooms`, `bathrooms` and `monthly_usd_cents`, plus source, terms and expiration. A partnerâ€™s private unit and listing identifiers stay out of public responses. See [partner integration](../../../docs/partner-rental-listings.md).
- Tenant property photo uploads, moderation, per-property gallery pagination and owner withdrawal use the [tenant photo API](../../../docs/tenant-photos.md). Review-linked images require both published review status and photo approval.
- Dated federal project counts and bedroom groups are served on property profiles and the [USDA project browser](../../../docs/usda-rental-projects.md).

- [Rental listing search](../../../docs/api.md#rental-application-search) combines Boston Metrolist and NYC Housing Connect at `GET /api/rentals`. The listing key is per publisher application and address. Never require a local building match to display the publisher link. Keep dated USDA counts separate.

- Active partner ads use `kind=advertised` on the same endpoint, with the manager’s published terms and listing URL. [Buildium](../../../docs/buildium.md) requires a manager agreement. Private unit IDs remain internal.
