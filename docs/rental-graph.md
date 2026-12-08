# Landlord portfolios and tenant reviews

The public application API accepts JSON POST requests at `/api/graphql`. The example retrieves the property selected by the renter alongside its amenity scores, plus the first five documented rentals in the landlord's portfolio. Supply a real landlord ID from Discover. Historical reviews retain their rental reference when management changes. The selection can also omit the property when a legacy review has no linked address.

```graphql
query LandlordExperience($id: ID!) {
  landlord(id: $id) {
    name
    reviewCount
    rentals(first: 5) {
      items { role verification sourceURL effectiveFrom effectiveTo property { id address city state } }
      nextCursor
    }
    reviews(first: 5) {
      items { handle rating body property { id address } propertyScores { category score } }
      nextCursor
    }
  }
}
```

Follow the numeric cursor with `after`. Each connection accepts 1–50 rows. Request-local DataLoaders group aliases and related fields into parameterized PostgreSQL queries. The server caps input at 64 KiB, query parsing at 3,000 tokens and weighted traversal complexity at 1,200. Private tenancy dates, identities behind handles and unpublished submissions stay in the authenticated administration APIs. The schema and Go generator configuration live in the repository. [Schema](../internal/graph/schema.graphqls)

The primary database hashes each stable landlord identity into one of eight PostgreSQL partitions. A compact ID registry preserves original foreign keys, review subjects and URLs. Existing ingestion jobs continue to upsert by source identity. Two streaming copies on the same VM serve eligible public reads and share the pilot's disk and machine failure domain. Clients that need a read immediately after a change can send `X-Read-Consistency: primary`. [Physical reader provisioning](../deploy/replicas/install.sh)

## Massachusetts apartments

The MassGIS importer downloads two apartment-use classes (111 and 112) from the statewide property tax parcel feature layer. It requests fiscal year, site address, assessment and parcel IDs, construction year, building square footage and unit count. A published rental address must match the same ZIP, city and normalized street and resolve to exactly one assessment. Repeated or conflicting assessments are kept out of ambiguous matches. Each displayed assessment cites its source and fiscal year. The job runs monthly with an atomic snapshot. MassGIS calls these records public domain and specifies the accompanying attribution. [State dataset](https://www.mass.gov/info-details/massgis-data-property-tax-parcels) · [MassGIS reuse guidance](https://www.mass.gov/info-details/massgis-frequently-asked-questions)
