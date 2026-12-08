pass

December 7, 2026. All 43 Gherkin scenarios and 234 steps passed with the real API routes and an isolated PostgreSQL/PostGIS schema per scenario. The full run took 40.4 seconds. A separate rerun of representative approval and response publication passed after that scenario switched to the staff approval API.

The offline ingestion and registry tests passed. Go vet passed for the acceptance, ingestion and registry packages. The normalization benchmark and the three parallel HTTP search benchmarks completed locally.
