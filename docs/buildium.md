# Publish manager-authorized Buildium rentals

**Pilot status, December 9, 2026.** No manager has authorized a live account. Tests use fixtures. The scheduled job does nothing when the agreement directory is empty. Live account permissions, ordering and inventory remain unverified.

RentSay publishes advertisements for approved Massachusetts and New York properties. The manager supplies the public source name and listing destination. Buildium is the software provider. Owner and manager links come separately from the directory's documented relationships.

## Manager setup

1. Obtain written approval to retrieve, store and publicly display the manager's selected rental advertisements on RentSay. Record the state, properties, allowed fields, approved public attribution and terms URLs, display end time and withdrawal contact.
2. A **Buildium Premium** account administrator enables Open API in **Settings → Application settings**, then creates a dedicated key in **Settings → Developer Tools → Create API Key**. Grant **Rentals → Listings → View** and **Rentals → Rental properties and units → View**. The importer only reads listings. Leave write, tenant, applicant and accounting access disabled. [Buildium setup](https://developer.buildium.com/) · [Retrieve all listings](https://developer.buildium.com/#operation/ExternalApiListings_GetListingsAsync)
3. Transfer the client ID and one-time secret through the agreed secure secret-sharing channel. Keep them out of messages, tickets, source control, logs and shell arguments.
4. Verify each Buildium property ID against the manager's street address, city, state and ZIP and the exact RentSay `properties.identity_key`. Resolve ambiguous addresses before including them. The importer checks the supplied key and state. It relies on the operator to confirm that both systems identify the same building. Open the manager's public listing URL signed out and confirm the correct property and current advertisements.

## Agreement file

This fictional example is deliberately disabled. Its placeholders have no live authorization. Prepare a separate file for each manager, state and agreement. Set `Authorized` to `true` only after approval and verification. The CLI accepts one JSON document up to 2 MiB on standard input.

```json
{
  "Authorized": false,
  "License": {
    "ID": "example-ma-01",
    "State": "MA",
    "Title": "Example Property Management",
    "URL": "https://rentals.example.org/about",
    "Terms": "https://rentals.example.org/listing-terms"
  },
  "DisplayUntil": "2027-06-30T23:59:59-04:00",
  "ClientID": "FICTIONAL-CLIENT-ID",
  "ClientSecret": "FICTIONAL-SECRET",
  "ListingHost": "rentals.example.org",
  "AllowRent": true,
  "AllowLayout": true,
  "AllowUnitLabel": false,
  "Properties": [
    {
      "PropertyID": 12345,
      "PropertyKey": "example:ma:fictional-building",
      "ListingURL": "https://rentals.example.org/buildings/example"
    }
  ]
}
```

- `License.ID` takes 1–64 lowercase letters, digits, underscores or hyphens and must start with a letter or digit. Use a future RFC 3339 `DisplayUntil` with a time zone.
- Include 1–1,000 unique positive Buildium property IDs. Use HTTPS URLs without embedded credentials, query strings or fragments. Every `ListingURL` must use the exact `ListingHost`. Exclude private leasing and application links.
- Set each permission independently. `AllowRent` publishes monthly asking rent, `AllowLayout` covers bedroom and bathroom counts, and `AllowUnitLabel` covers the public unit number. Omitted flags default to false. Private account identifiers, contacts, notes and files stay out of the public listing.

## Verify and schedule

Apply migrations through 033 and the worker grants. Before enabling the schedule, test the first authorized account in an isolated environment with the same importer and verified crosswalk. Confirm `GET /v1/rentals/units/listings` accepts `entitytype=Property`, the approved `entityid`, and **`orderby=Unit.Id asc`**. Confirm the `X-Total-Count` header, strictly increasing unit IDs and complete pages of up to 100 records. Compare the count and approved displayed fields against the manager's records. A failed page or out-of-scope record leaves the prior publication intact.

For the isolated check, point `DATABASE_URL` at the isolated primary and run `go run ./cmd/import-buildium < /secure/approved-manager.json`. The command writes to the selected database. Use a manager-approved account and configuration.

On the pilot VM, install the verified agreement from a protected staging location as a regular root-owned file with mode `0600`. Symlinks are rejected. Run these commands in a root shell using the actual approved filename.

```sh
cd /opt/rentsay
install -d -o root -g root -m 0700 /etc/rentsay/buildium
install -o root -g root -m 0600 /root/approved-manager.json /etc/rentsay/buildium/manager-ma.json
flock -n /run/lock/rentsay-buildium.lock /bin/bash deploy/refresh-buildium.sh
journalctl -t rentsay-buildium -n 20
```

The [cron schedule](../deploy/rentsay-imports.cron) runs the [refresh script](../deploy/refresh-buildium.sh) at minute 12 every four hours UTC. It reads `/etc/rentsay/buildium/*.json` into the running worker. Manual runs print results directly. Scheduled runs use the `rentsay-buildium` journal tag.

Check `/api/rentals?kind=advertised&state=MA` or the NY equivalent. Verify attribution, address, outbound link, optional fields and `checked_at` against the successful run. Each successful snapshot withdraws missing listings. An explicit empty snapshot withdraws all listings in that scope. Public display ends at agreement expiration, listing expiration or 12 hours after the last successful refresh, whichever comes first.

## Revoke

Remove the agreement from the cron directory and have the manager retire the key. Revoke the stored agreement using its actual state and ID. This example uses the fictional ID above. The command needs no Buildium credentials.

```sh
cd /opt/rentsay
docker compose -f compose.yaml -f deploy/compose.gcp.yaml exec -T worker import-buildium -revoke <<'JSON'
{"License":{"State":"MA","ID":"example-ma-01"}}
JSON
```

Revocation removes the agreement's listings, units and revisions and prevents another sync under that ID. Verify the listings have disappeared from the directory and property pages. A later authorization or a change of client ID or listing host needs a new agreement ID.

## Opt-in request template

**Subject — Permission to publish your rental listings on RentSay**

Hello [manager name],

RentSay helps renters find advertised homes and research the people and companies associated with each property. Would you like us to publish selected Massachusetts or New York listings from your Buildium account and link applicants directly to your public listing pages?

Please confirm which properties we may include, whether we may store and display rent, bedroom and bathroom counts and public unit labels, and when permission should end. Please include your preferred public business name, source and terms links, and the contact who can request corrections or withdrawal.

We refresh every four hours and hide listings after twelve hours without a successful update. If you opt in, we’ll coordinate a separate secure handoff for a dedicated read-only key and verify the address mapping with you. Please keep credentials and tenant or applicant information out of your reply.

Thank you,

[RentSay contact]
