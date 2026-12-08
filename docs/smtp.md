# Account verification and staff email

## RentSay account email

The production worker sends tenant verification mail from `accounts@rentsay.com` through the verified RentSay domain in Resend. It uses STARTTLS on port 587 with a sending key limited to that domain. The private support group received one signup email on December 8, 2026 and the signed-in test account confirmed it. Secret Manager holds the SMTP key and separate Google OAuth credentials. The VM reads its restricted runtime configuration. [Resend SMTP](https://resend.com/docs/send-with-smtp)

RentSay registered its Google OAuth client and free Resend account with the support group under the approved provider agreements. [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy) · [Resend terms](https://resend.com/legal/terms-of-service) · [Resend acceptable use](https://resend.com/legal/acceptable-use)

## Optional staff moderation mail

The Go worker can email one configured staff mailbox or distribution group when a tenant review, landlord response or moderation request enters the queue. Delivery is off by default. Messages contain a generic staff instruction, the configured sender and recipient, and an opaque Message-ID. Submission text, tenant aliases, case IDs, property addresses and verification documents stay inside the application.

## Choose a Workspace relay identity

A Google Workspace administrator with Gmail routing privileges must configure the **SMTP relay service** in the Admin console under **Apps → Google Workspace → Gmail → Routing**. Select the permitted sender group, enable required TLS and limit the relay to your authorized sending infrastructure. Provision a mailbox or sender address that meets that rule and a staff-owned destination. A Google Cloud project alone does not supply a Workspace relay account. [Google Workspace relay setup](https://support.google.com/a/answer/2956491?hl=en)

For an authorized IP relay, use the worker's reserved public egress address, such as the address on the deployment's Cloud NAT gateway. Enter that address in Workspace's approved IP list. Leave the worker's SMTP username and password empty. If the egress address changes, update the rule before restarting delivery. Ensure the deployment permits outbound TCP 587. [Sending email from Compute Engine](https://docs.cloud.google.com/compute/docs/tutorials/sending-mail)

For authenticated submission, enable SMTP authentication on the relay rule and configure a sender account your administrator permits to authenticate using SMTP AUTH PLAIN over TLS. Where Workspace policy permits app passwords, use an app-specific password for an eligible account with 2-Step Verification. If the domain requires an OAuth-only client, select the approved fixed-IP relay deployment here. Provision SMTP secrets through the deployment's secret store. [Workspace relay authentication](https://support.google.com/a/answer/2956491?hl=en) · [Google app passwords](https://support.google.com/accounts/answer/185833)

Publish SPF for the actual sending services in the domain's single SPF policy. Add the Workspace DKIM selector as a DNS TXT record and enable DKIM signing in the Admin console. Configure DMARC for the From domain, monitor alignment and reporting, then choose the enforcement level appropriate for the domain. [SPF](https://support.google.com/a/answer/33786) · [DKIM](https://support.google.com/a/answer/174124) · [DMARC](https://support.google.com/a/answer/2466580)

## Configure the worker

Apply migration 008 and the runtime-role grants. Supply these environment variables to every worker replica and restart the workers. The example uses the reserved `.invalid` domain so it cannot address a real mailbox.

```dotenv
SMTP_ENABLED=true
SMTP_HOST=smtp-relay.gmail.com
SMTP_PORT=587
SMTP_FROM=notifications@example.invalid
SMTP_MODERATION_TO=moderation@example.invalid
SMTP_USERNAME=
SMTP_PASSWORD=
```

The relay hostname and port above are the application defaults. The client requires STARTTLS with a trusted certificate matching the hostname and TLS 1.2 or later. It transmits optional authentication and message data after certificate verification. At worker startup, `SMTP_ENABLED=false` disables new enqueues and cancels pending notifications from the previous route generation. Keep all replicas on the same route settings during rollout. An SMTP transaction already in flight may finish.

## Delivery behavior

### Tenant account verification

Set `AUTH_EMAIL_VERIFICATION=true` on the API and worker and set `PUBLIC_ORIGIN` to the public HTTPS site. For local development, the origin may use loopback HTTP. The worker uses `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM` and either both `SMTP_USERNAME` and `SMTP_PASSWORD` or a configured IP-authorized relay. Keep the SMTP credentials on the worker. `SMTP_ENABLED` and `SMTP_MODERATION_TO` govern the separate staff notification route. Tenant verification uses the private email supplied by the signed-in account.

The worker negotiates STARTTLS with certificate validation before sending the envelope or credentials. It generates a random token for each delivery and stores its digest after relay acceptance. Temporary delivery errors retry up to six attempts with backoff. Links expire 24 hours after the request. A new request invalidates its predecessor. The account verifies its link while signed in. Verification messages contain only the public site's confirmation URL and instructions. To inspect queue health without reading recipient information, run `SELECT count(*) FILTER (WHERE sent_at IS NULL AND attempts<6) AS queued, count(*) FILTER (WHERE sent_at IS NULL AND attempts>=6) AS exhausted FROM auth_email_challenges WHERE expires_at>now()`.

### Google sign-in configuration

Create a Google OAuth web client with authorized redirect URI `<PUBLIC_ORIGIN>/api/auth/google/callback`. Configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` on the API. The server requests only the OpenID and email scopes. Use the Google subject for identity and a separate random handle for public reviews. The application stores its session after verification and discards the provider tokens. [Google OpenID Connect documentation](https://developers.google.com/identity/openid-connect/openid-connect)

### Staff notices

The API transaction inserts an outbox record only for new submissions made after a worker enables the route. Rolling back the submission rolls back the notification. Enabling the integration does not backfill prior reviews or requests. A change of sender or recipient starts a fresh route generation.

Workers claim with a 60-second lease and limit each SMTP conversation to 15 seconds. Transient failures retry after 30 seconds, one minute, two minutes, four minutes and eight minutes. A permanent SMTP 5xx response or exhaustion of six attempts moves the item to `dead`. An interrupted worker leaves an expiring lease for another worker to reclaim. An ambiguous network failure after the relay accepts a message can lead to a duplicate. Retries retain the same Message-ID. Delivery is measured at relay acceptance.

An enabled worker removes sent and cancelled records older than 30 days. Dead records retain their UUID, source type, target ID, attempt count and a generic failure label for staff investigation. Inspect counts with `SELECT state,count(*) FROM staff_mail_outbox GROUP BY state`. After correcting a relay configuration issue, an operator can requeue a selected dead row for the **current** route under its existing UUID by setting its state to `pending`, its attempts to zero, its due time to `now()`, and its lease, last error and finished time to NULL.

## Verification

```sh
go test ./internal/mailnotify -count=1
go test ./acceptance -run '^TestTransactionalStaffNotifications$' -count=1
```

The SMTP fixture listens only on loopback and negotiates TLS with a test CA. It covers fixed-IP and authenticated delivery, missing STARTTLS and an untrusted certificate. The database test uses an isolated PostGIS schema, a synthetic recipient and an in-memory delivery callback. It covers rollback, disabled history, all three submission types, retries, terminal errors and recipient changes. These tests do not submit mail to Google or any external recipient.
