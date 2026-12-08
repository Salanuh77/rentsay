CREATE TABLE partner_listing_agreements(
 source_id text PRIMARY KEY REFERENCES sources, endpoint_hash bytea NOT NULL,
 listing_host text NOT NULL, display_until timestamptz NOT NULL,
 fields smallint NOT NULL CHECK(fields BETWEEN 0 AND 7), active boolean NOT NULL,
 checkpoint text NOT NULL DEFAULT ''
);
ALTER TABLE rental_units
 ADD COLUMN source_id text REFERENCES partner_listing_agreements,
 ADD COLUMN external_id text,
 ADD COLUMN label text,
 ADD COLUMN bedrooms integer CHECK(bedrooms BETWEEN 0 AND 50),
 ADD COLUMN bathrooms numeric(4,1) CHECK(bathrooms BETWEEN 0 AND 50),
 ADD COLUMN updated_at timestamptz,
 ADD CHECK ((source_id IS NULL AND external_id IS NULL) OR (source_id IS NOT NULL AND external_id IS NOT NULL AND updated_at IS NOT NULL)),
 ADD UNIQUE(source_id,property_id,external_id), ADD UNIQUE(id,source_id,property_id);
ALTER TABLE rental_listings ADD COLUMN unit_id bigint, ADD COLUMN withdrawn_at timestamptz, ADD COLUMN monthly_usd_cents bigint CHECK(monthly_usd_cents>=0),
 ADD FOREIGN KEY(unit_id,source_id,property_id) REFERENCES rental_units(id,source_id,property_id);
CREATE TABLE partner_listing_versions(
 source_id text NOT NULL REFERENCES partner_listing_agreements, external_id text NOT NULL,
 updated_at timestamptz NOT NULL, PRIMARY KEY(source_id,external_id)
);
CREATE INDEX rental_listings_by_property ON rental_listings(property_id,id DESC) WHERE withdrawn_at IS NULL;
CREATE VIEW public_rental_listings AS
SELECT l.id,l.property_id,l.source_id,l.external_id,l.url,l.expires,
 CASE WHEN (a.fields&1)>0 THEN u.label END AS unit_label,
 CASE WHEN (a.fields&2)>0 THEN u.bedrooms END AS bedrooms,
 CASE WHEN (a.fields&2)>0 THEN u.bathrooms END AS bathrooms,
 CASE WHEN (a.fields&4)>0 THEN l.monthly_usd_cents END AS monthly_usd_cents
FROM rental_listings l JOIN sources s ON s.id=l.source_id
LEFT JOIN partner_listing_agreements a ON a.source_id=l.source_id
LEFT JOIN rental_units u ON u.id=l.unit_id
WHERE l.withdrawn_at IS NULL AND (s.feed<>'partner-graphql' OR (a.active AND a.display_until>now() AND l.expires>=current_date));
