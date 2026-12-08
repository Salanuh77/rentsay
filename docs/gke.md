# RentSay on Google Kubernetes Engine

The live pilot runs on Compute Engine. These manifests prepare an alternative GKE Autopilot deployment in Iowa. Rendering and validation are local. The cluster, registry, global address, database and private evidence service are operator-owned prerequisites.

## Budget and existing assets

The existing E2 medium VM, 24 GB boot disk, 16 GB data disk, static regional address and snapshots have an approved planning range of $30–45/month. Adding the GKE configuration exceeds that range. At 730 hours, the minimum active web, API and worker Pods request 1 vCPU, 2 GiB RAM and 3 GiB ephemeral storage combined. Iowa general-purpose Autopilot list prices of $0.0445/vCPU-hour, $0.0049225/GiB-hour and $0.0001389/GiB-hour produce **about $40/month** for those Pods. An external forwarding-rule pricing tier starting at $0.025/hour adds **about $18.25/month**. Combined with the existing pilot, budget roughly **$88–103/month** before CronJobs, scaling, database hosting, storage, data processing, NAT, logs and registry storage. Check the requests GKE actually admits. Its $0.10/hour cluster management charge can be offset by the eligible $74.40 monthly billing-account credit if available. Prices checked December 8, 2026. [GKE pricing](https://cloud.google.com/kubernetes-engine/pricing) · [Network pricing](https://cloud.google.com/vpc/network-pricing)

The VM's Compose database and evidence endpoint use private Docker networks. Inventory PostgreSQL, attachments, source cursors, evidence deletion and email queues, and Caddy/DNS before moving traffic. Keep the existing VM and snapshot/restore path available through cutover. Reserve a separate **global** address for the GKE external Ingress. The existing VM address is regional. [Current deployment](gcp.md)

## Prepare a target

1. Obtain budget approval and provision a VPC-native Linux GKE Autopilot cluster with Dataplane V2, an IPv4 Pod secondary range, GKE Ingress, NEG support, metrics and the Google-managed certificate controller. Grant the node identity image-reader access to the chosen Artifact Registry repository. Provide outbound access to public dataset publishers, supported mail transport and identity providers as enabled. [GKE ingress configuration](https://cloud.google.com/kubernetes-engine/docs/how-to/ingress-configuration) · [GKE network policies](https://cloud.google.com/kubernetes-engine/docs/how-to/network-policy)
2. Provide a private PostgreSQL endpoint reachable from that VPC with hostname-verified TLS. Match the source PostgreSQL major version (18 on the pilot) and install PostGIS and pg_trgm. Restore a backup, preserving schema ownership, sequence values, migration history, account data and ingestion checkpoints. Rehearse on an isolated copy. The database owner runs migrations. Create LOGIN roles atlas_api and atlas_worker before applying grants. Set passwords through a secure admin channel, revoke CREATE on schema public from PUBLIC, and grant USAGE on public to the two runtime roles. Match the existing owner in your dump or remap restore ownership explicitly. Provision enough database connections for 12 per live Go process. Four API replicas plus a rolling surge, one worker, two overlapping distinct CronJobs and migration could request up to 108 connections. Allow administrative headroom. [Existing role setup](../deploy/init-roles.sh)
3. Restore private evidence objects with their original keys and verify access from the target VPC over TLS before enabling uploads. Use a separate test bucket for the rehearsal. Copying database rows alone leaves referenced objects behind.
4. Publish the Go image from the root Dockerfile and the web image from the web directory. Use linux/amd64. Record the two full regional Artifact Registry references with their sha256 digests. Set the public hostname and restrict the browser Maps key to its HTTPS referrer and Maps Embed API.

## Render and validate

These shell examples use Bash. Set GO_IMAGE and WEB_IMAGE to the published digest references, HOST to the public hostname, POD_CIDR to the actual cluster IPv4 Pod range and IP_NAME to the reserved **global IPv4 resource name**. Keep rendered releases outside the repository.

```sh
render() {
  python3 deploy/gke/render.py --go-image "$GO_IMAGE" --web-image "$WEB_IMAGE" \
    --host "$HOST" --pod-cidr "$POD_CIDR" --ip-name "$IP_NAME" "$@"
}
render --output /tmp/rentsay-staged
render --output /tmp/rentsay-active --activate-jobs
python3 -m unittest discover -s deploy/gke -v  # requires PyYAML 6
kubeconform -strict -summary -kubernetes-version 1.33.0 \
  -schema-location 'https://raw.githubusercontent.com/yannh/kubernetes-json-schema/e62c03bd5a52fd34ff6ac28d083e2a300e0ae7c1/{{.NormalizedKubernetesVersion}}-standalone{{.StrictSuffix}}/{{.ResourceKind}}{{.KindSuffix}}.json' \
  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/b47880ea17febcd167ee477066b2dee882a5c37a/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
  /tmp/rentsay-staged /tmp/rentsay-active
```

With an approved target, fetch cluster credentials, confirm the cluster and project, and pass the exact context to every command. Kubernetes admission and GKE-specific controller outcomes require the actual cluster.

```sh
k() { kubectl --context "${KUBE_CONTEXT:?set the approved cluster context}" "$@"; }
k cluster-info
k apply -f /tmp/rentsay-staged/00-namespace.yaml
```

## Supply credentials

In namespace rentsay, provision the following secret keys from your secret manager or permission-restricted files. Limit access to namespace secrets and workload creation. Restrict each secret to the keys listed. Rotate dependent Pods after updating values.

- **rentsay-owner-db**, **rentsay-api-db**, **rentsay-worker-db** each contain DATABASE_URL for the matching role. Use sslmode=verify-full and sslrootcert=/etc/rentsay/db-ca/ca.crt in each URI. Percent-encode credential components. Supply the trusted public CA as ConfigMap rentsay-db-ca, key ca.crt. The migration Job alone receives the owner connection.
- **rentsay-moderator** contains MODERATOR_TOKEN. **rentsay-evidence** contains S3_ENDPOINT (host and port), S3_BUCKET, S3_REGION, S3_ACCESS_KEY, S3_SECRET_KEY and S3_TLS=true when preserving or enabling evidence.
- Optional **rentsay-maps** contains MAPS_EMBED_BROWSER_KEY. Optional **rentsay-google** contains the paired GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET for the API.
- Optional **rentsay-account-mail** contains AUTH_EMAIL_VERIFICATION for API and worker. Configure and test the transport before requiring verification. **rentsay-smtp** is worker-only and contains SMTP_HOST, SMTP_PORT, SMTP_FROM and any paired authentication credentials. Staff notices also require SMTP_ENABLED and SMTP_MODERATION_TO. Use a test receiver during rehearsal and leave external delivery disabled. [SMTP configuration](smtp.md)

```sh
k -n rentsay create configmap rentsay-db-ca --from-file=ca.crt=/secure/db-ca.pem \
  --dry-run=client -o yaml | k apply -f -
# Repeat with a distinct restricted env file for each required Secret.
k -n rentsay create secret generic rentsay-api-db --from-env-file=/secure/rentsay-api-db.env \
  --dry-run=client -o yaml | k apply -f -
```

## Release, cut over and roll back

1. Apply the image-specific migration Job and wait for success before starting the release. It takes the database migration lock, syncs registry metadata and reapplies the embedded privilege SQL. Inspect failed Job logs before retrying. Confirm the application version can coexist with the old schema consumers during a rolling release.

   ```sh
   R=/tmp/rentsay-staged
   k apply -f "$R/10-migrate.yaml" &&
   k -n rentsay wait --for=condition=complete --timeout=61m -f "$R/10-migrate.yaml" &&
   k apply -f "$R/20-application.yaml" &&
   k apply -f "$R/21-cronjobs.yaml"
   k -n rentsay rollout status deployment/rentsay-api
   k -n rentsay rollout status deployment/rentsay-web
   ```

2. Inspect Service endpoints, HPA metrics and target DB readiness. The initial deployment runs one API and one web Pod, zero workers, and two suspended CronJobs. API and web scale by CPU to four and six replicas respectively. The web Service is the only Ingress backend. The edge explicitly replaces the client IP header, and API access is restricted to web Pods by NetworkPolicy. The service health check uses /favicon.ico. The API readiness endpoint /api/health queries the database.
3. Apply 30-edge.yaml only after approving external load-balancer charges. Verify the backend is healthy. Point the DNS hostname to the global IP and wait for the managed certificate to become Active. Google validates DNS before activation. Plan a maintenance window for this dependency or preprovision compatible certificate coverage for a zero-gap cutover. The supplied Ingress serves one canonical hostname. Preserve production aliases with separate HTTPS redirect/certificate coverage before moving their DNS. Validate real host and scheme on authentication, search, a known profile, the evidence workflow and the redirect paths. [Managed certificates](https://cloud.google.com/kubernetes-engine/docs/how-to/managed-certs)
4. Before enabling GKE background work, fence the previous writer and schedulers. On the pilot, pause tenant writes for the final copy, move /etc/cron.d/rentsay-imports outside cron.d, stop the old Compose worker, and wait for any launched import processes to exit. If switching to a copy of PostgreSQL, take the final consistent database and evidence copy, restore and recheck migrations, counts and queues. Keep test queues and SMTP settings separate. Point exactly one public writable deployment at the authoritative store.
5. Apply the active 20-application.yaml and 21-cronjobs.yaml only after confirming the old schedulers have stopped. The single Recreate worker handles the leased source and photo queues, evidence deletion and enabled mail. Its external NYC flag delegates HPD/PLUTO to the Kubernetes CronJob at minute 17 hourly. The HPD refresh checks the daily freshness interval. The Minneapolis violations CronJob runs at 07:24 UTC. Both forbid overlap within their own schedule and have bounded deadlines and retries. Inspect Jobs, worker logs and database source last-success dates. Continue deploying the **active** configuration on later releases.
6. For rollback, suspend the CronJobs, let active Jobs finish, and scale the GKE worker to zero before restarting equivalent Compose processes and restoring its cron file. Keep a single authoritative database and object store. If either received new writes, reconcile those writes before switching traffic. Changing DNS or rolling back a Deployment image does not revert database schemas or reconcile data. Keep the GKE edge until DNS has propagated. Retire paid infrastructure only after a separate verified decision.
