# RentSay

A landlord and property-manager directory for tenants. Search a name, address, ZIP, city or state to find a person's or organization's sourced rental relationships. A profile combines its property map, role and source history, published tenant reviews, verified replies, official violations and authorized listings when available.

[Open the RentSay pilot](https://rentsay.com)

## Run the app

With Docker and Compose installed, run these commands from the repository root.

```sh
python scripts/configure.py
docker compose up -d --build
```

Open [RentSay](http://localhost:3000). PostgreSQL starts with PostGIS and pg_trgm. The migration job loads the source registry and the worker begins its first import. Search results appear as pages commit. Coverage counts update when each state/feed scan finishes. Restarting the worker resumes its committed checkpoint.

The Windows workspace used for the initial build also has a native installation. With its generated .env and local PostgreSQL cluster, run `./scripts/start-local.ps1` in PowerShell. It prints the loopback URL when the app responds.

## Data and tenant contributions

The active registry includes five government housing datasets scoped across the 50 states, plus Minneapolis active rental licenses. The nationwide feeds cover public, assisted, insured-assisted and tax-credit housing. Minneapolis records identify the rental owner of record. New York City HPD supplies registered individual and corporate owners. Boston assessments identify recorded apartment owners. USDA Rural Development publishes assisted rural rental projects and named management agents. PLUTO supplies parcel coordinates for matching borough, block and lot identifiers. The application keeps source observations, effective dates and verification status distinct. [Source registry](docs/source-registry.md)

Reviews are tied to the entity reviewed during a tenancy, including after changes of owner or manager. Renters can create a pseudonymous account, submit a landlord or rental property, propose an owner or manager relationship and report corrections. A review can also score noise, pests, heating and cooling, plumbing, safety, common areas, accessibility and overall condition for the rental address. Staff approval publishes community submissions and reviews. Reviews and representative replies enter a staff queue. An optional private S3-compatible bucket accepts redacted tenancy proof. Staff endpoints support confirmation, replies, correction resolution and evidence-backed identity decisions. [API reference](docs/api.md)

## Project layout

- `web/` contains the Next.js, React and TypeScript frontend, MapLibre property maps, unit tests and Playwright journeys.
- `cmd/api/`, `cmd/worker/`, `cmd/migrate/` and `cmd/import-feed/` build independent Go entry points. `internal/` contains their domain logic.
- `db/` contains ordered PostgreSQL migrations and sqlc queries. Regenerate bindings with `sqlc generate`.
- `registry/` holds publisher mappings and state-specific coverage records. [Deployment, ingestion and cost assumptions](docs/operations.md)
- `acceptance/` holds executable Gherkin features and isolated PostGIS fixtures. [Test commands and benchmarks](acceptance/README.md)
- The [agent directory](AGENTS.md) routes work through ICM stage contracts and checked handoffs. The [rental discovery UX skill](.agents/skills/landlord-discovery-ux/SKILL.md) translates research on Yelp, Apartments.com and JustFix into product design and evaluation guidance.

## Verify a change

```sh
go vet ./...
go test ./...
cd web
npm ci
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

Set TEST_DATABASE_URL to a disposable PostgreSQL database with extension and schema-creation privileges to execute the database-backed cases. GitHub Actions provisions it, runs the race detector, tests desktop and mobile browser flows and starts a fresh Compose stack. The Google Cloud pilot uses a persistent data disk with scheduled snapshots. Moderators review tenant submissions before publication. [Operations guide](docs/operations.md)

## Operator and QA references

- [Operator guide for manually invoiced sponsorships](docs/sponsorships.md)
- [GCP deployment and custom domain](docs/gcp.md)
- [Google Workspace SMTP relay](docs/smtp.md)
- [Chrome DevTools and Playwright bug-hunting skill](.agents/skills/rentsay-browser-qa/SKILL.md)
- [Browser regression findings](docs/web-bug-hunt.md) and [API bug fixes](docs/api-bug-hunt.md)
