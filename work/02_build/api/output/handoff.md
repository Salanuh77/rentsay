# Go API delivery

The [API manual](../../../../docs/api.md) covers search, coverage, sessions, reviews, moderation, evidence and staff identity operations. [The server](../../../../cmd/api/main.go) mounts both [public and tenant handlers](../../../../internal/api) and the separate [staff operations](../../../../internal/ops).

The shared HTTP contract is implemented. Search ranks exact names and separates same-name profiles using their IDs. Profile publication exposes only the public handle and moderated review fields. PostgreSQL serialization prevents duplicate reviews on concurrent submissions. Staff publication updates rating aggregates and the audit log transactionally.

The accepting deployment must configure its browser origin, cookie transport and optional private object bucket. A separate S3 integration check belongs to release. Each production region needs evidence and human moderation capacity.

See [the lane verdict](check.md).
