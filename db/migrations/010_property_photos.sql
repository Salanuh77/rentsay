CREATE TABLE property_photo_sync (
 publisher text PRIMARY KEY,
 next_due timestamptz NOT NULL DEFAULT now(),
 lease_until timestamptz,
 lease_token text,
 last_success timestamptz,
 last_error text
);

CREATE TABLE property_photos (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 property_id bigint NOT NULL REFERENCES properties(id) ON DELETE CASCADE,
 publisher text NOT NULL REFERENCES property_photo_sync(publisher),
 external_key text NOT NULL,
 address text NOT NULL,
 city text NOT NULL,
 state char(2) NOT NULL,
 zip text NOT NULL,
 url text NOT NULL CHECK(url LIKE 'https://%'),
 source_url text NOT NULL CHECK(source_url LIKE 'https://%'),
 address_evidence_url text NOT NULL CHECK(address_evidence_url LIKE 'https://%'),
 license text NOT NULL CHECK(length(license) > 0),
 license_url text NOT NULL CHECK(license_url LIKE 'https://%'),
 attribution text NOT NULL CHECK(length(attribution) > 0),
 caption text NOT NULL CHECK(length(caption) > 0),
 checked_at timestamptz NOT NULL,
 withdrawn_at timestamptz,
 UNIQUE(publisher,external_key)
);
CREATE INDEX active_property_photos ON property_photos(property_id,id) WHERE withdrawn_at IS NULL;
CREATE INDEX property_photo_address ON properties(lower(address), lower(city), state);
