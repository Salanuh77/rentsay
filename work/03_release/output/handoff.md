# RentSay pilot release

The release process publishes a checked Git archive to the pilot and verifies the same revision in the six Linux account workspaces across the web and QA hosts. The [operator guide](../../../docs/detached-agent-jobs.md) covers detached commands, per-account logs and the read-only Seattle browser check. The primary and two local read replicas share the pilot VM. The [cloud QA workflow](../../../docs/gcp-qa.md) uses a separate Spot instance.

The public GCP pilot starts at [Discover](https://rentsay.com/discover). The directory lists registered individuals, companies and housing authorities. Accounts can submit landlords, properties, evidence and tenancy-period reviews for moderation. Street photographs link to the original photographer, license and address evidence. Aerial images and nearby panoramas carry their own geographic labels.

Businesses can [request a local placement](https://rentsay.com/advertise). The operator agrees a price and dates, generates a printable invoice, and activates the campaign after receiving payment. Matching campaigns share one labeled slot. The operator can view aggregate referrals and stop a placement. [Sponsorship commands](../../../docs/sponsorships.md)

The single-VM deployment has a persistent data disk, scheduled snapshots, a daily inspection cron and independent database-backed data refreshes. The custom domain serves the pilot over HTTPS. Tenant account verification uses Resend SMTP with a verified sender on rentsay.com. Google sign-in uses the RentSay support group. [Hosting](../../../docs/gcp.md) · [SMTP](../../../docs/smtp.md)
