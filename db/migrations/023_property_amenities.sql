INSERT INTO property_categories(slug) VALUES ('laundry'),('parking'),('elevators'),('internet');

ALTER TABLE nyc_hpd_parcels ADD COLUMN amenities_updated bigint NOT NULL DEFAULT 0;
CREATE INDEX nyc_parcel_amenity_refresh ON nyc_hpd_parcels(amenities_updated,bbl) WHERE bbl IS NOT NULL;

CREATE TABLE property_amenity_facts(
 property_id bigint NOT NULL REFERENCES properties ON DELETE CASCADE,
 category text NOT NULL REFERENCES property_categories,
 source_key text NOT NULL,
 source_record text NOT NULL,
 detail text NOT NULL,
 source_title text NOT NULL,
 source_url text NOT NULL CHECK (source_url LIKE 'https://%'),
 observed_at timestamptz NOT NULL,
 PRIMARY KEY(property_id,category,source_key)
);
CREATE TABLE property_amenity_refreshes(source_key text PRIMARY KEY, checked_at timestamptz NOT NULL);
