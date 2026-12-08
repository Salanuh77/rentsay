CREATE TABLE nyc_hpd_parcels(
 property_id bigint PRIMARY KEY REFERENCES properties ON DELETE CASCADE,
 bbl bigint CHECK(bbl BETWEEN 1000000001 AND 5999999999),
 pluto_updated bigint NOT NULL DEFAULT 0,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','matched','unmatched')),
 checked_at timestamptz
);
CREATE INDEX nyc_hpd_parcel_batch ON nyc_hpd_parcels(pluto_updated,bbl) WHERE bbl IS NOT NULL;
