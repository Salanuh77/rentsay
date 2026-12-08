# Building photographs

Public photos link the photographer, the Wikimedia Commons file, its individual reuse license, and an address record that identifies the rental. The publishing pipeline uses complete addresses and independently collected rental records. [Wikimedia Commons reuse guide](https://commons.wikimedia.org/wiki/Commons:Reusing_content_outside_Wikimedia)

## Acquisition

Two complementary sources feed the same PostgreSQL photo table.

- Reviewed files use an explicit building-to-address crosswalk. The [California and Minnesota manifests](../internal/propertyphotos/seeds) retain the reviewed Wikimedia file title and SHA1, local address and independent address evidence. During a refresh the worker confirms the same image bytes, depicted building, author and license. Changed or removed images leave the public gallery after a complete refresh.
- Automatic discovery reads the [verified geographic collections](../internal/propertyphotos/cities.json). The December 7, 2026 inventory covers 80 cities in 36 states and statewide collections in the 14 remaining states. The 108 categories contained 4,656 file memberships when checked. These counts include overlaps and photographs that lack building or reuse evidence.

The worker reads the Wikimedia API in batches of 20 files and requests current file metadata and publisher-generated 960-pixel previews. It accepts supported versions of CC BY, CC BY-SA and CC0 and retains the artist or publisher's requested attribution. The photo itself loads from Wikimedia. No Commons account or commercial image key is required.

A discovery caption must identify a building, its city and a street address. The street and locality must match one government-backed property identity in PostgreSQL. Statewide categories additionally require the caption to name the matching city and state together. Apartment names, category names and nearby coordinates alone cannot establish the match. Address ranges, interiors, neighborhoods and uncertain subjects enter a private research queue. The evidence link shows the precise municipal rental license or HUD address query. Automated discovery uses imported Minneapolis licenses, HUD addresses, current New York City HPD building registrations and Boston assessed apartment parcels. NYC evidence links return building fields, and Boston evidence links return parcel and site-address fields. Existing reviewed files stay in their original collection.

The first nationwide pass on December 7, 2026 completed all 94 geographic jobs and assessed 4,642 file records. Sixteen automatically matched photos joined 18 reviewed photographs. Together they covered 30 distinct buildings in California, Colorado, Minnesota, New York, Ohio, Washington and Wisconsin. Eligibility depends on the evidence available for each specific property.

## Refreshes and operations

Apply the database migrations, run the standard worker and allow HTTPS to Wikimedia Commons. The process checks up to four due sources every five minutes. PostgreSQL assigns each new geographic collection a deterministic first slot across 24 hours. Successful updates repeat daily. A partly indexed property set gets an hourly retry. Each source holds a 15-minute lease. All application workers and CLI instances share a PostgreSQL rate budget of one Wikimedia metadata request per second. The rate budget observes publisher Retry-After responses.

The importer checkpoints each page and commits its continuation token with the candidate assessments. One attempt reads up to 48 pages and resumes unfinished work ten minutes later. Snapshot completion publishes eligible matches and withdraws stale files. Transport and parsing failures leave the previous gallery in place and schedule another attempt in 30 minutes. A changed catalog starts a fresh scan. The public gallery is stored independently from unverified candidates.

An operator or scheduler can refresh a particular source. The same leases and request budget apply.

```sh
go run ./cmd/import-property-photos -source wikimedia-commons-ca
go run ./cmd/import-property-photos -source commons-discovery-ca-los-angeles
go run ./cmd/import-property-photos -source commons-discovery-wv-statewide
```

To recheck geographic registrations, install Python 3 with requests and the PostgreSQL client, export DATABASE_URL and run `python scripts/refresh_photo_cities.py`. The script checks the 12 largest qualifying municipal housing inventories per state against apartment categories and geographic parent categories. It checks additional residential or state-level apartment collections for areas without a city match. The JSON [registry](../internal/propertyphotos/cities.json) records each collection's direct file count, geographic evidence and check date. Rebuild the worker after refreshing the registry.

Operators can inspect source state and the private queue with the worker or administrative database role.

```sql
SELECT publisher, next_due, last_success, last_error FROM property_photo_sync ORDER BY publisher;

SELECT publisher, disposition, reason, count(*)
FROM photo_discovery_records GROUP BY publisher, disposition, reason;

SELECT file_id, file_title, reason FROM photo_discovery_records
WHERE disposition = 'review' ORDER BY publisher, file_id LIMIT 100;
```

Reviewing a queued file requires independent evidence of the specific depicted property and a supported reuse license. To approve it, add the checked file and evidence to a reviewed seed collection and run its refresh. Preserve each source's primary address proof and the original attribution.

## Landlord albums

Each verified photograph belongs to a rental address. A landlord album collects photographs through documented or approved rental relationships. Photos of the Ogden Apartment Hotel in Minneapolis include the building, entrance and exterior sign. The album captions retain the dates available from each photographer. Building detail photos can predate the current rental relationship. Nearby Street View and credited aerial imagery have separate labels. [Ogden Apartment Hotel photographs](https://commons.wikimedia.org/wiki/Category:Ogden_Apartment_Hotel)

## Imagery on rental records

Discover uses a current, documented rental from each landlord's portfolio. When an address-matched photograph is available, its source and license accompany the image. Other rental rows request an outdoor Google Street View image when they enter the viewport. The request identifies the rental address or its mapped point. A nearby panorama may show the opposite side of a street. When the provider has no image or its quota is exhausted, the site tries a credited aerial view if it has suitable coordinates. An unavailable image is shown explicitly. [Street View requests and missing coverage](https://developers.google.com/maps/documentation/streetview/request-streetview)

The GCP pilot's HTTP-referrer-restricted public Maps key permits Maps Embed and Street View Static. The Static API project quota is 300 billable requests per day, at most 9,300 in a 31-day month. On December 8, Google published a 10,000-request monthly free allowance for this SKU. Street View is requested directly by the visitor's browser. The scheduled Commons import maintains the separate collection of licensed building photographs. [Google pricing](https://developers.google.com/maps/billing-and-pricing/pricing) · [Street View policies](https://developers.google.com/maps/documentation/streetview/policies)

Zillow's Bridge listing output requires an invitation and authorization from each participating MLS. Apartments.com requires prior written consent for commercial reuse of its listing material. Photos from those sources need a corresponding grant before publication on RentSay. [Zillow MLS API](https://www.zillowgroup.com/developers/api/mls-broker-data/mls-listings/) · [Apartments.com terms](https://www.apartments.com/grow/about/terms-of-service)
