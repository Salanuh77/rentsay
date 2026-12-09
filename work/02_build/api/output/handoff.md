# Go API delivery

The [API manual](../../../../docs/api.md) covers search, coverage, sessions, reviews, moderation, evidence and staff identity operations. [The server](../../../../cmd/api/main.go) mounts both [public and tenant handlers](../../../../internal/api) and the separate [staff operations](../../../../internal/ops).

The shared HTTP contract is implemented. Search ranks exact names and separates same-name profiles using their IDs. Profile publication exposes only the public handle and moderated review fields. PostgreSQL serialization prevents duplicate reviews on concurrent submissions. Staff publication updates rating aggregates and the audit log transactionally.

The accepting deployment must configure its browser origin, cookie transport and optional private object bucket. A separate S3 integration check belongs to release. Each production region needs evidence and human moderation capacity.

See [the lane verdict](check.md).

Migration 009 adds typed directory submissions, moderator mail notifications and eight property-rating categories. Signed-in contributors can propose a public landlord, an address, or a relationship. Moderators approve the proposal against existing records or explicitly distinguish same-name identities. Accepted relationships retain their community provenance. New public property profiles summarize individual dimensions from published landlord reviews. Each review keeps its original landlord and property references.

The property photo worker reconciles licensed publisher records against exact rental addresses. Each public photograph includes its creator, license, publisher page and address evidence. Discovery now groups equally relevant individuals, companies, public authorities and other roles and supports filtering by group. Search cursors include the group and ranking position.

The NYC HPD job joins individual-owner registration contacts to registered building addresses. PLUTO supplies an optional parcel point keyed by official borough, block and lot. Both jobs run in the background worker. The [API reference](../../../../docs/api.md) includes the manual refresh commands, provenance fields and pagination details.

Migrations 017 and 018, [account endpoints](../../../../docs/api.md) and [mail configuration](../../../../docs/smtp.md) support Google sign-in, explicit linking to a recently authenticated existing account, and configurable private address confirmation. The verification worker shares the TLS SMTP transport with staff notifications and runs its own transactional queue. Existing handle/password accounts remain eligible to contribute.

Landlord photo albums and mapped-property albums use the entire publicly sourced portfolio, with scoped keyset pagination and a dated relationship per property. Nearby building cards sort by spherical distance and include nullable direct album links. [API contract](../../../../docs/api.md)
See [physical read replicas](../../../../docs/postgres-replicas.md) and [tenant photos](../../../../docs/tenant-photos.md) for release configuration, API routes and local verification.
The [USDA statistics contract](../../../../docs/usda-rental-projects.md) covers report dates, matched addresses, pagination, the scheduled backfill and verification. Migration 029 stores project facts, and migration 030 supports the separate Metrolist opportunity arrays.
