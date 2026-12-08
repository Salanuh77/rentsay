CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE TABLE sources (
 id text PRIMARY KEY, state char(2) NOT NULL, feed text NOT NULL, title text NOT NULL,
 url text NOT NULL, license_url text NOT NULL, upstream_count integer NOT NULL, enabled boolean NOT NULL,
 publisher_modified timestamptz NOT NULL, checked date NOT NULL, priority int NOT NULL,
 last_success timestamptz, imported integer NOT NULL DEFAULT 0
);
CREATE TABLE landlords (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, identity_key text NOT NULL UNIQUE, name text NOT NULL,
 kind text NOT NULL CHECK (kind IN ('individual','corporation','LLC','housing authority','management organization','recorded owner','leasing agent')),
 rating_sum bigint NOT NULL DEFAULT 0, review_count integer NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX landlord_name_trgm ON landlords USING gin (lower(name) gin_trgm_ops);
CREATE INDEX landlord_name_fts ON landlords USING gin (to_tsvector('simple',name));
CREATE TABLE landlord_aliases (landlord_id bigint REFERENCES landlords, alias text NOT NULL, PRIMARY KEY(landlord_id,alias));
CREATE TABLE business_entities (jurisdiction text, registration_id text, landlord_id bigint NOT NULL REFERENCES landlords, PRIMARY KEY(jurisdiction,registration_id));
CREATE TABLE properties (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, identity_key text NOT NULL UNIQUE,
 address text NOT NULL, city text NOT NULL, state char(2) NOT NULL, zip text NOT NULL,
 point geography(Point,4326), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX property_point ON properties USING gist(point);
CREATE INDEX property_location ON properties(state,city,zip);
CREATE INDEX property_address ON properties USING gin(lower(address) gin_trgm_ops);
CREATE INDEX property_city_trgm ON properties USING gin(lower(city) gin_trgm_ops);
CREATE INDEX property_zip ON properties(zip);
CREATE TABLE rental_units(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, property_id bigint REFERENCES properties NOT NULL, unit_ref text NOT NULL, UNIQUE(property_id,unit_ref));
CREATE TABLE relationships(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, landlord_id bigint NOT NULL REFERENCES landlords,
 property_id bigint NOT NULL REFERENCES properties, source_id text NOT NULL REFERENCES sources, external_id text NOT NULL,
 role text NOT NULL CHECK(role IN ('owner','manager','housing authority','leasing agent','recorded owner','landlord')),
 verification text NOT NULL CHECK(verification IN ('documented','verified','submitted')), confidence real NOT NULL CHECK(confidence BETWEEN 0 AND 1),
 effective_from date, effective_to date, observed_at timestamptz NOT NULL DEFAULT now(), withdrawn_at timestamptz,
 CHECK(effective_to IS NULL OR effective_from IS NULL OR effective_to>=effective_from)
);
CREATE UNIQUE INDEX relationship_active ON relationships(source_id,external_id,role) WHERE withdrawn_at IS NULL;
CREATE INDEX relationship_portfolio ON relationships(landlord_id,property_id);
CREATE INDEX relationship_address ON relationships(property_id,landlord_id);
CREATE TABLE source_records(source_id text REFERENCES sources, external_id text, property_id bigint REFERENCES properties NOT NULL, hash text NOT NULL, seen_run bigint NOT NULL, PRIMARY KEY(source_id,external_id));
CREATE TABLE housing_violations(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, property_id bigint REFERENCES properties NOT NULL, source_id text REFERENCES sources NOT NULL, external_id text NOT NULL, description text NOT NULL, issued date NOT NULL, UNIQUE(source_id,external_id));
CREATE TABLE rental_listings(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,property_id bigint NOT NULL REFERENCES properties, source_id text NOT NULL REFERENCES sources, url text NOT NULL, expires date NOT NULL);
CREATE TABLE rental_registrations(source_id text REFERENCES sources,registration text,property_id bigint NOT NULL REFERENCES properties,expires date, PRIMARY KEY(source_id,registration));
