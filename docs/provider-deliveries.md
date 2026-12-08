# Importing a licensed delivery

The existing Go `import-feed` command resolves each record against an existing property in the selected state, stages it with PostgreSQL COPY and commits the whole delivery. Operators can first use `tools/provider/convert.py MANIFEST SOURCE OUTPUT` for publisher CSV, JSON, GeoJSON, Parquet, JSON-LD, embedded JSON or a static HTML table. Install `tools/provider/requirements.txt` in an ingestion environment. The converter projects an explicit field list and completes the output atomically. The approved field mappings, stable publisher ID and the source and rights URLs belong in the publisher-specific job configuration.

```json
{
  "format": "geojson",
  "rights_url": "https://publisher.example/terms",
  "type": "registration",
  "fields": {"id": "license_number", "property": "matched_rentsay_key", "date": "expires_on"}
}
```

This example describes the contract. Run the matching stage on the licensed delivery first so each property reference contains a verified RentSay identity. Accepted event types are registration, violation and listing. A listing requires a public HTTPS URL and expiration date. A violation requires a public description and issue date. Validate every completed file through the Go importer. An incoming file can be retried without duplicating source IDs.

For an approved page whose data requires JavaScript, `node web/scripts/read-publisher-page.mjs MANIFEST OUTPUT.json` runs one fresh Chrome context. Set `page`, `rights_url`, `browser_collection_authorized`, `mode` and the same field mapping. In `response` mode specify the exact same-origin JSON `endpoint`, optional GraphQL `operation` and dot-separated `items` path. In `table` mode specify the publisher's table `element_id`. Only the selected fields reach disk. Use output field names as the JSON converter's input mappings. Source-specific jobs remain responsible for rate limits, permission expiry, durable pagination and allowed retention. Prefer an authorized HTTP or bulk feed where available.
