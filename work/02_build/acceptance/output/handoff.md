# Acceptance suite release handoff

Run the [tenant and ingestion specifications](../../../../acceptance/features) with Go, Godog, PostGIS and the production HTTP handler. The [suite instructions](../../../../acceptance/README.md) include the required database settings and load benchmark command.

The suite covers pseudonymous authentication, same-name records, address and radius lookup, result cursors, provenance, dated ownership, identity review, optional evidence, publication, disputes, official responses, duplicate requests and rollback on invalid input. Each scenario works in an isolated database schema. Five worker scenarios exercise two-page imports, conditional requests, retries, checkpoints, withdrawals, terminal failure and conflicting identifiers on successive pages.

The [adapter tests](../../../../internal/ingest/adapter_test.go) replay a real HUD publisher excerpt, check missing or invalid data, cancellation and error responses. [Identity tests](../../../../internal/ingest/identity_test.go) cover disambiguating HUD building IDs and limiting the public fields from a municipal license. The [registry tests](../../../../registry/registry_test.go) validate coverage for every state and check the metadata used to configure ingestion.

The repeatable load benchmark uses 400 synthetic managers and 4,000 synthetic properties. A four-worker, eight-iteration local smoke benchmark exercised all three query paths. It establishes execution on a small fixture. Production traffic capacity and national-scale latency require measurements with representative deployment data.

The Gherkin suite explicitly disables private storage in its unavailable-storage scenario. A separate [opt-in integration test](../../../../acceptance/evidence_storage_test.go) exercises the production routes, S3 service and deletion worker against the local private bucket. The [development launcher](../../../../scripts/start-evidence.ps1) starts the loopback SeaweedFS process. Load the gitignored environment before starting the API and worker.

The [Minneapolis importer](../../../../docs/municipal-violations.md) has its own publisher fixtures and [property association tests](../../../../acceptance/municipal_test.go). Two real imports of the November 8–December 7, 2026 processing window produced the same 498 property-level observations.

The [Google Workspace relay configuration](../../../../docs/smtp.md) describes opt-in staff moderation notices. [SMTP tests](../../../../internal/mailnotify/smtp_test.go) negotiate TLS on loopback. [Outbox tests](../../../../acceptance/mailnotify_test.go) use a test schema and a synthetic delivery callback.

The [directory contribution scenarios](../../../../acceptance/features/contributions.feature) cover sign-in, private pending proposals, identical retries, approved public evidence, reviews of newly approved relationships and independent landlord or property suggestions. [Property rating scenarios](../../../../acceptance/features/property_scores.feature) verify the property association, separate landlord and property ratings, per-category counts and the effect of moderation.

State coverage pages fetch active directory feeds and publicly link parcel and address research by locality. The [coverage integration test](../../../../acceptance/coverage_detail_test.go) exercises PostgreSQL counts and dates, manual imports and the public metadata field list. The [browser scenario](../../../../web/tests/e2e/state-coverage.spec.ts) follows the state link and verifies the displayed sources.

The [photo discovery integration tests](../../../../acceptance/photo_discovery_test.go) verify that interrupted scans resume, incomplete snapshots stay private and changed rights withdraw a published image. Independent clients share one database-backed publisher budget and honor a common retry pause. The [acquisition guide](../../../../docs/property-photos.md) documents archived evidence and repeating jobs.

Directory Gherkin checks distinguish same-name landlords by their current documented rental addresses and exclude former management from representative imagery. The [row image fixture](../../../../web/tests/e2e/landlord-thumbnails.spec.ts) checks photographer credits, address-only panorama lookup, coordinate-based aerial fallback and missing imagery. The [read-only production pilot](../../../../web/tests/pilot/directory-imagery.spec.ts) compares Google request addresses or USGS crop coordinates against the directory and property records, with browser image artifacts and request traces disabled.
