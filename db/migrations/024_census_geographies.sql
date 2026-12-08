CREATE TABLE census_boundary_sources (
    dataset text PRIMARY KEY,
    vintage integer NOT NULL CHECK (vintage BETWEEN 2000 AND 2100),
    layer text NOT NULL,
    scope text NOT NULL,
    product text NOT NULL CHECK (product IN ('cartographic','tiger')),
    source_url text NOT NULL,
    last_modified text,
    sha256 char(64) NOT NULL,
    records integer NOT NULL CHECK (records > 0),
    imported_at timestamptz NOT NULL,
    checked_at timestamptz NOT NULL
);

CREATE TABLE census_geographies (
    dataset text NOT NULL REFERENCES census_boundary_sources ON DELETE CASCADE,
    geoid text NOT NULL,
    geoidfq text,
    name text NOT NULL,
    state_fips text,
    state_code text,
    lsad text,
    geom geometry(MultiPolygon,4326) NOT NULL CHECK (NOT ST_IsEmpty(geom)),
    PRIMARY KEY (dataset,geoid)
);
CREATE INDEX census_geography_name ON census_geographies USING gin(lower(name) gin_trgm_ops);
CREATE INDEX census_geography_state ON census_geographies(state_fips,dataset);
CREATE INDEX census_geography_id ON census_geographies(geoid);

-- Subdivision limits the geometry decoded for a point lookup, including coastal areas.
CREATE TABLE census_boundary_parts (
    dataset text NOT NULL,
    geoid text NOT NULL,
    geom geometry(Polygon,4326) NOT NULL,
    FOREIGN KEY (dataset,geoid) REFERENCES census_geographies ON DELETE CASCADE
);
CREATE INDEX census_boundary_parts_area ON census_boundary_parts USING gist(geom);
CREATE INDEX census_boundary_parts_key ON census_boundary_parts(dataset,geoid);
CREATE INDEX properties_census_point ON properties USING gist((point::geometry)) WHERE point IS NOT NULL;

CREATE VIEW property_census_geographies AS
SELECT DISTINCT p.id AS property_id,b.dataset,b.geoid
FROM properties p JOIN census_boundary_parts b ON ST_Covers(b.geom,p.point::geometry)
WHERE p.point IS NOT NULL;
