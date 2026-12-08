# RentSay GCP pilot

The dedicated project is `rentsay-prod-297256085`. Its Debian 12 Compute Engine instance `rentsay-web` is in `us-central1-a`. An E2 medium machine runs the Compose services. Docker data uses the boot disk; PostgreSQL, private evidence, TLS state and runtime settings use the attached 16 GB persistent data disk. A daily GCP snapshot schedule retains seven days of data-disk snapshots. The dedicated VPC permits inbound web traffic and SSH via Identity-Aware Proxy. The guest has no attached cloud service account.

The public entry point uses HTTPS through Caddy. The temporary hostname is `rentsay.136-65-97-184.sslip.io`. Its A record resolves to RentSay’s reserved regional IPv4 address `136.65.97.184`. The domain registrar remains under the owner's control.

## Release from the repository

Create a release archive with `git archive --format=tar.gz -o release.tar.gz HEAD`. Use `gcloud compute scp --tunnel-through-iap` to transfer the archive, then use `gcloud compute ssh --tunnel-through-iap` to open the VM. Specify the project and zone above explicitly. For first provisioning, the project-scoped [bootstrap](../deploy/bootstrap-gcp.sh) initializes the designated data disk and installs Docker. For a release, extract the archive into /opt/rentsay and run the following command on the VM.

```sh
sudo bash /opt/rentsay/deploy/release-gcp.sh rentsay.136-65-97-184.sslip.io
```

Inspect services with `sudo docker compose -f compose.yaml -f deploy/compose.gcp.yaml ps` in /opt/rentsay. Use the same two manifests for logs and restart operations. Check /api/health, /api/coverage and a real address lookup over HTTPS after releasing. Validate backup recovery into an isolated disk and VM before relying on the pilot for long-term retention. The first restore drill is an operator follow-up.

## Connect the purchased domain

At GoDaddy, create an A record for `@` with value `136.65.97.184`. After public DNS resolves, set SITE_HOST to rentsay.com and PUBLIC_ORIGIN to https://rentsay.com in /srv/rentsay/data/runtime.env on the VM. Run the release command using rentsay.com as its hostname. Caddy requests the TLS certificate and Next and Go use the same public origin for authenticated writes. Configure the www alias and an explicit redirect if you also want that hostname.

For staff notifications, follow the [Google Workspace SMTP relay instructions](smtp.md). Google Cloud permits outbound SMTP submission on port 587. Workspace must authorize the sender domain and relay, and the operator must choose a recipient. [Google Cloud SMTP documentation](https://docs.cloud.google.com/compute/docs/tutorials/sending-mail)

## Pilot operating costs

The approved planning range is $30–45/month for the VM, disks, snapshots and public IPv4 at low traffic. Traffic, storage growth and retained snapshots can change billing. Charges continue while provisioned. Check the billing console for actual usage. [Compute Engine pricing](https://cloud.google.com/compute/all-pricing)
