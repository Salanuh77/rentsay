---
name: rentsay-listing-evidence
description: Reconcile a manager-approved inventory sample with RentSay advertised rentals before a Buildium release or when prices and withdrawals differ.
---

# Verify manager inventory

Start with the [manager agreement](../../../docs/buildium.md) and check the state, public destination, permitted fields and date of the last successful import. A marketing contact cannot establish ownership. Only an approved property mapping can link a unit to the directory.

## Compare evidence offline

Use a manager-provided sample or sanitized, visible facts from an authorized public page review. For Unbrowse reports, accept only these approved facts. Exclude raw captures, routes, sessions, account fields and application links. Follow the [source register](../../../docs/listing-source-access.md) for reuse permissions.

Prepare a JSON array in the ignored .local directory. Use the exact public URL, state, address, bedroom count and monthly USD cents for each advertisement. Use zero bedrooms for a studio and null for withheld prices or bedrooms.

    [{"url":"https://example.org/availability","state":"MA","address":"12 Main St","bedrooms":0,"monthly_usd_cents":165000}]

Save the complete response from GET /api/rentals?kind=advertised&state=MA&limit=100 in .local. For several pages concatenate the items, preserve total and set next_offset to null after the last page. Run from the checkout for one approved publisher host at a time.

    python .agents/skills/rentsay-listing-evidence/scripts/compare.py .local/sample.json .local/rentals.json example.org

The check prints counts and never writes to RentSay. A duplicate can indicate a stale withdrawal. A missing record can indicate a changed price, scope, expiry or mapping. Verify the current manager feed before changing data. Follow the [Chrome checks](../rentsay-browser-qa/SKILL.md) after reconciliation.
