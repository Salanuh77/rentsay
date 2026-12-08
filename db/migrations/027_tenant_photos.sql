CREATE TABLE tenant_photos (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 account_id bigint NOT NULL REFERENCES accounts,
 property_id bigint NOT NULL REFERENCES properties,
 review_id bigint REFERENCES reviews,
 raw_key text NOT NULL UNIQUE,
 display_key text NOT NULL UNIQUE,
 mime text NOT NULL CHECK (mime IN ('image/jpeg','image/png')),
 expected_bytes integer NOT NULL CHECK (expected_bytes BETWEEN 1 AND 5242880),
 caption text NOT NULL CHECK (char_length(caption) BETWEEN 1 AND 240),
 rights_version smallint NOT NULL CHECK (rights_version=1),
 status text NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading','pending','approved','rejected','removed')),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '5 minutes'
);
CREATE INDEX tenant_photos_property_approved ON tenant_photos(property_id,id DESC) WHERE status='approved';
CREATE INDEX tenant_photos_account ON tenant_photos(account_id,created_at DESC);
CREATE INDEX tenant_photos_pending ON tenant_photos(id) WHERE status='pending';
