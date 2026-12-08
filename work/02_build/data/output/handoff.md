# Data handoff

The worker schedules five HUD datasets across all 50 states and Minneapolis rental licensing. Each source carries its own checkpoint. The [source registry](../../../../docs/source-registry.md) describes where the feeds apply. County and state discovery candidates carry reuse and geography notes in the [regional inventory](../../../../registry/regional/README.md). The public coverage pages distinguish active feeds from sources still under review.

Minneapolis processed violation observations use an independent [import command](../../../../cmd/import-minneapolis-violations/main.go). It matches existing licensed addresses and retains the city's source and recorded processing date. Publication of an observation on an address does not establish that a specific owner caused it.

NYC HPD individual and corporate owner contacts publish separate, registration-scoped relationships and coverage counts. Property coordinates use the registered building’s borough, block and lot and take up to 6,000 new tax lots per hourly refresh. [NYC import](../../../../internal/nychpd/import.go)

The photo worker schedules regional Commons collections in all 50 states, checks reuse rights and matches an exact rental address before publication. Its publisher-wide request budget, checkpoints and withdrawals are persisted in PostgreSQL. [Photo sources and checks](../../../../docs/property-photos.md)
