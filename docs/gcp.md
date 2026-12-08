# RentSay GCP pilot

The dedicated project is `rentsay-prod-297256085`. Its Debian 12 Compute Engine instance `rentsay-web` is in `us-central1-a`. An E2 medium machine runs the Compose services. Docker data uses the boot disk; PostgreSQL, private evidence, TLS state and runtime settings use the attached 16 GB persistent data disk. A daily GCP snapshot schedule retains seven days of data-disk snapshots. The dedicated VPC permits inbound web traffic and SSH via Identity-Aware Proxy. The guest has no attached cloud service account.

The public entry point is [rentsay.com](https://rentsay.com). Caddy redirects www and the earlier hostname `rentsay.136-65-97-184.sslip.io` to the canonical origin. The apex A record resolves to RentSay’s reserved regional IPv4 address `136.65.97.184`.

## Release from the repository

Create a release archive with `git archive --format=tar.gz -o release.tar.gz HEAD`. Use `gcloud compute scp --tunnel-through-iap` to transfer the archive, then use `gcloud compute ssh --tunnel-through-iap` to open the VM. Specify the project and zone above explicitly. For first provisioning, the project-scoped [bootstrap](../deploy/bootstrap-gcp.sh) initializes the designated data disk and installs Docker. For a release, extract the archive into /opt/rentsay and run the following command on the VM.

```sh
sudo bash /opt/rentsay/deploy/release-gcp.sh rentsay.com
```

Inspect services with `sudo docker compose -f compose.yaml -f deploy/compose.gcp.yaml ps` in /opt/rentsay. Use the same two manifests for logs and restart operations. Check /api/health, /api/coverage and a real address lookup over HTTPS after releasing. Validate backup recovery into an isolated disk and VM before relying on the pilot for long-term retention. The first restore drill is an operator follow-up.

## Domain and certificate configuration

In /srv/rentsay/data/runtime.env set SITE_HOST=rentsay.com and PUBLIC_ORIGIN=https://rentsay.com. Keep the alias list exactly as shown. Caddy needs a space after its address delimiter. The www CNAME points to the apex. Certificate issuance requires both names to resolve publicly. Restrict the Street View browser key to the canonical HTTPS referrer and Maps Embed API.

```dotenv
SITE_ALIASES="www.rentsay.com, rentsay.136-65-97-184.sslip.io"
```

Validate with `docker compose -f compose.yaml -f deploy/compose.gcp.yaml run --rm --no-deps -T edge caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile`. After updating runtime.env recreate the edge service using `up -d --no-deps edge` with the same two Compose files.

For staff notifications, follow the [Google Workspace SMTP relay instructions](smtp.md). Google Cloud permits outbound SMTP submission on port 587. Workspace must authorize the sender domain and relay, and the operator must choose a recipient. [Google Cloud SMTP documentation](https://docs.cloud.google.com/compute/docs/tutorials/sending-mail)

## Pilot operating costs

The [GKE operations guide](gke.md) covers a separately costed Kubernetes deployment, including migration, scaling, scheduled imports and cutover.

The approved planning range is $30–45/month for the VM, disks, snapshots and public IPv4 at low traffic. Traffic, storage growth and retained snapshots can change billing. Charges continue while provisioned. Check the billing console for actual usage. [Compute Engine pricing](https://cloud.google.com/compute/all-pricing)

## Scheduled imports

The API reads a local DB-IP City Lite MMDB for optional approximate location. The release downloads the public database and the VM refreshes it at 06:37 UTC on the third day of each month. The updater verifies the publisher checksum and atomically replaces the file. On a missing or unknown US area the endpoint returns 404. For local testing, run `python deploy/refresh-city-area.py --directory /path/to/geoip` and set CITY_AREA_MMDB to the generated dbip-city-lite.mmdb before starting the API. Pages using the lookup credit and link to DB-IP under CC BY 4.0. [DB-IP City Lite and license](https://db-ip.com/db/download/ip-to-city-lite)

The Debian host uses UTC. The release installs /etc/cron.d/rentsay-imports for the daily 07:24 Minneapolis inspection refresh. A file lock prevents overlapping runs and transient failures retry twice before the next daily attempt. Inspect diagnostic output with `journalctl -t rentsay-violations`. The worker independently schedules the state feeds, NYC rental-owner data, and property-photo discovery in PostgreSQL. Their checkpoints and successful refresh times survive service restarts.

The annual ZIP lookup is generated from Census Gazetteer representative points and shipped in small, versioned files. A ZIP search fetches one local prefix file. The image gallery publishes matched street-level photos with the source, license, photographer and address evidence. A separately credited USGS/USDA NAIP aerial image shows the vicinity of a mapped point in the contiguous states. [Census Gazetteer](https://www.census.gov/geographies/reference-files/time-series/geo/gazetteer-files.2026.html) · [NAIP imagery](https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer)

Street-level panoramas open on request through Google Maps Embed. They use the closest available outdoor viewpoint to the property's published coordinate. The pilot key is restricted to its HTTPS hostname and to the Maps Embed API. Google lists this API at no charge. [Embed billing](https://developers.google.com/maps/documentation/embed/usage-and-billing)
