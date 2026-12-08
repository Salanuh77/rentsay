---
name: rentsay-market-expansion
description: Evaluate a new RentSay rental market, verify competitor coverage claims, and qualify public sources for dated landlord, property and building-condition records.
---

# RentSay market expansion

Start with the renter's question and jurisdiction. A statewide search may draw on a city registration program, a county parcel file and federal program data with different boundaries. Check existing adapters and coverage before proposing a new source. [Source registry](../../../docs/source-registry.md) · [Data lane](../../../work/02_build/data/CONTEXT.md)

For competitive research, record the first-party page, date, geography and exact claim. A company can accept reviews across the US while aggregating public records in only a few cities. Separate what its profiles visibly show, what its help pages attribute to a publisher, and the official sources you independently find. If an upstream feed is unidentified, say so. [NYC and Boston worked examples](../../../docs/openigloo-market-research.md)

For each official candidate, identify the record unit, geography, stable identifier, update method, effective dates, field definitions and reuse terms. Check current publisher metadata and a minimal sample or aggregate. A registry, parcel map and 311 system typically answer three different questions. State what a successful match allows RentSay to display.

- Prefer an explicit rental registration or license for a rental role. Read the published role of each contact. Use the premises address. Keep management, officers, agents and assessed ownership distinguishable. A housing-program site can be useful with no published owner.
- Test the join with real versioned identifiers where available. Check one-to-many registrations, reused IDs, overlapping sources, condominiums and missing coordinates. A name alone cannot establish a shared review subject across filings. Label parcel points as parcel locations.
- Treat complaints, official violations, filings and dispositions as different events. Keep events on the property when evidence cannot tie the event date to an owner. Omit personal contact fields, case narratives, apartment-level complainant details and owner mailing addresses from public records.
- For an import, measure upstream eligible rows, accepted relationships, distinct sites and mapped sites separately. Verify repeated and failing refreshes against PostgreSQL. A partial snapshot should leave the last successful publication in place. Keep unlicensed, ambiguous or purely geographic leads in the discovery registry with their mapping purpose.

Deliver the market decision with the supporting publisher links, eligible roles, coverage gaps and dated local counts. Use the acceptance lane to exercise the change from a renter's search through the profile and record evidence. Distinguish verified development results from deployed counts. [Acceptance workflow](../../../work/02_build/acceptance/CONTEXT.md)
