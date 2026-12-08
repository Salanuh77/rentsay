# Operating RentSay

## Services and storage

The web server proxies browser requests to the Go API. The API reads PostgreSQL and accepts tenant submissions. The independent worker retrieves publisher data. Migrations and role grants run before either service starts. Compose binds the frontend to loopback. To serve a domain, put TLS at the reverse proxy, set PUBLIC_ORIGIN to its HTTPS origin and COOKIE_SECURE=true. Back up PostgreSQL with pg_dump and routinely restore into a separate instance. Take a backup before upgrading a major database version.

Run `python scripts/configure.py` then `docker compose up -d --build`. Settings persist in the gitignored .env. Use `docker compose logs worker` for fetch errors. Start more workers with `docker compose up -d --scale worker=2`. Each worker services three concurrent jobs. Rate limits apply per process, so factor additional replicas into the publisher's request budget. Stop services with `docker compose down`. The named PostgreSQL volume persists.

## Coverage and recovery

Each state and feed has a separate schedule and resumable checkpoint. Job claims use SKIP LOCKED. The worker verifies its lease under a row lock before applying staged data and advancing the cursor in the same transaction. A full successful scan retires missing source associations. Weekly refreshes are measured from the last complete scan. Matching page validators reduce transfers where a publisher provides them. Failed pages retry with bounded exponential backoff and jitter. Monitor the following query from a database operator account.

```sql
SELECT s.id, s.last_success, s.imported, j.status, j.attempts, j.error, j.cursor_id
FROM sources s JOIN ingestion_jobs j ON j.source_id=s.id
WHERE j.status='dead' OR s.last_success < now()-interval '8 days'
ORDER BY s.last_success NULLS FIRST, s.id;
```

After addressing an upstream format or availability issue, requeue the affected source with its checkpoint intact.

```sql
UPDATE ingestion_jobs SET status='ready', attempts=0, due=now(), error=NULL
WHERE source_id='MD/public-developments' AND status='dead';
```

## Private tenancy evidence

Set S3_ENDPOINT (hostname and optional port), S3_REGION, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY for a dedicated private bucket. S3_TLS defaults to true. Grant the service object read, write and delete permission scoped to tenancy/. Configure a short object expiration period as a backstop for abandoned uploads. Apply retention rules to noncurrent versions too when versioning is enabled. Staff receive evidence through the authenticated download endpoint. The verification decision queues its object for the background worker to delete; the public profile receives a verified boolean. Send redacted proof and keep financial identifiers, signatures and unrelated household members off uploaded documents. Document review and dispute decisions require human staffing.

## Initial cost envelope

For a low-traffic pilot, a 4 GiB shared VM is about $24/month. A $5 object-store allowance plus $5–15 for off-host backups brings the initial estimate to $34–44/month. At 8 GiB the VM alone is about $48; allow roughly $60–100/month for a larger regional deployment with backups. A national high-traffic service with tens or hundreds of millions of indexed properties needs workload measurements, more disk, replica capacity and a separate restore budget. A starting planning range is $150–500+ per month, with traffic and index size determining the actual figure. Domain costs, moderation, paid datasets and engineering labor are separate. [VM rates](https://www.digitalocean.com/pricing/droplets) · [Object storage rates](https://docs.digitalocean.com/products/spaces/details/pricing/)

## Authorized partner and government feeds

`cmd/import-feed` reads JSON Lines on standard input. Give the command a stable provider key, state, public source title, source page and rights URL. Operator-imported data must have reuse rights and use a known property identity key from this directory. Each row has type, id, property and ISO date. A listing adds url and uses its expiration date. A violation adds a public description and uses its issue date. A registration uses its expiration date. Import only public rental information. The importer applies or rejects the complete input atomically. Stable upstream keys make replays idempotent. Listings expire on schedule. Registrations and violations preserve source attribution.

```sh
go run ./cmd/import-feed -provider "$PROVIDER" -state "$STATE" -title "$TITLE" -source "$SOURCE_URL" -terms "$TERMS_URL" < authorized.jsonl
```
