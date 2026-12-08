pass

December 7, 2026. All 43 Gherkin scenarios and 234 steps passed with the real API routes and an isolated PostgreSQL/PostGIS schema per scenario. The full run took 40.4 seconds. A separate rerun of representative approval and response publication passed after that scenario switched to the staff approval API.

The offline ingestion and registry tests passed. Go vet passed for the acceptance, ingestion and registry packages. The normalization benchmark and the three parallel HTTP search benchmarks completed locally.

The enabled S3 integration passed against the loopback SeaweedFS 4.57 store. Anonymous and tenant document reads were denied, the authorized staff download matched the uploaded bytes, classification updated the public badge, and the deletion worker removed the object and its queue entry. All listeners were bound to 127.0.0.1.

The Minneapolis municipal adapter tests passed, including exact and ambiguous matching, repeated imports, changed publisher snapshots and separation of processing dates from landlord-attributable issue dates. Go vet passed for the adapter, CLI, provider and acceptance packages.

The SMTP client passed its four loopback relay cases. The transactional staff notification suite passed against an isolated database schema for all three moderation event types, rollback, activation, retry, permanent rejection and recipient rotation. The development route remains disabled with zero queued messages.

The expanded Gherkin run passed all 52 scenarios and 309 steps in a 55.9-second acceptance package run with private object storage enabled. The additional scenarios cover approved community contributions, anonymous access, retry behavior, privacy, property scores and separate landlord ratings. Registry validation, state-detail HTTP integration, Go vet for the acceptance and coverage packages, and frontend TypeScript checking passed.

All Go packages passed with private evidence storage enabled following the photo rollout. Focused PostgreSQL tests confirmed scan resumption, published snapshot withdrawal and a single request budget across independent clients. Go vet passed for the acquisition, acceptance and worker packages. The first nationwide discovery scan completed 94 geographic registrations and produced 16 exact-address, rights-cleared photographs alongside 18 reviewed files.

The complete acceptance package passed against PostGIS. Desktop and mobile Chrome verified four directory-row image outcomes and measured the thumbnail beside its landlord name. Each browser then decoded three distinct Google Street View images in the deployed New York directory at 46 West 84 Street, 821 9 Avenue and 194 Bay Street. Both also decoded the Google image for 1516 S 12th St in Louisville and opened its matching rental record.
