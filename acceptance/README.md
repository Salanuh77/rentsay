# Executable product specifications

The feature files describe discovery by address and location, landlord identity, historical relationships, private tenancy evidence, pseudonymous review submission, moderation, staff responses and import recovery. Godog drives the production HTTP handler, database migrations, PostGIS queries and worker against a local fixture publisher.

Provide a dedicated disposable PostgreSQL database with PostGIS and pg_trgm available. Set `TEST_DATABASE_URL` to its connection string. The test user needs permission to create schemas and install either missing extension. Each scenario creates a unique schema, starts its own API server, and drops that schema at completion. The publisher fixtures never call government endpoints during tests.

Run from the repository root. In the configured Windows development environment, `. ./scripts/env.ps1` loads the local test connection.

```sh
go test ./acceptance -v -count=1
go test ./internal/ingest ./registry -count=1
go test ./internal/ingest -run '^$' -bench NormalizeAndHash -benchmem
go test ./acceptance -run '^$' -bench DirectorySearch -cpu=4 -benchtime=3s -benchmem
```

The directory benchmark sends parallel HTTP requests through the Go handler against an isolated fixture of 400 generated managers and 4,000 generated properties, in addition to the two-household acceptance fixture. It reports name, address and geographic searches separately. Its wall-clock results depend on the local database and CPU. Without a test database, Go skips the database suite and benchmark and still runs offline adapter and registry tests.
