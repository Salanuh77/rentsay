# Acceptance suite release handoff

Run the [tenant and ingestion specifications](../../../../acceptance/features) with Go, Godog, PostGIS and the production HTTP handler. The [suite instructions](../../../../acceptance/README.md) include the required database settings and load benchmark command.

The suite covers pseudonymous authentication, same-name records, address and radius lookup, result cursors, provenance, dated ownership, identity review, optional evidence, publication, disputes, official responses, duplicate requests and rollback on invalid input. Each scenario works in an isolated database schema. Five worker scenarios exercise two-page imports, conditional requests, retries, checkpoints, withdrawals, terminal failure and conflicting identifiers on successive pages.

The [adapter tests](../../../../internal/ingest/adapter_test.go) replay a real HUD publisher excerpt, check missing or invalid data, cancellation and error responses. [Identity tests](../../../../internal/ingest/identity_test.go) cover disambiguating HUD building IDs and limiting the public fields from a municipal license. The [registry tests](../../../../registry/registry_test.go) validate coverage for every state and check the metadata used to configure ingestion.

The repeatable load benchmark uses 400 synthetic managers and 4,000 synthetic properties. A four-worker, eight-iteration local smoke benchmark exercised all three query paths. It establishes execution on a small fixture. Production traffic capacity and national-scale latency require measurements with representative deployment data.

The acceptance suite explicitly disables the private object endpoint and exercises its unavailable response. The release lane owns the enabled S3-compatible storage check.
