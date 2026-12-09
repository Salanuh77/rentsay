-- Keep all house numbers, unit designations and directions. Only normalize
-- common street suffixes, case, whitespace and trailing punctuation.
CREATE FUNCTION metrolist_street(input text) RETURNS text
LANGUAGE SQL IMMUTABLE STRICT PARALLEL SAFE AS $$
    WITH cleaned AS (
        SELECT regexp_replace(upper(btrim(input,' ., ')), '[[:space:]]+', ' ', 'g') street
    )
    SELECT regexp_replace(street, ' [A-Z]+$', CASE substring(street FROM ' [A-Z]+$')
        WHEN ' STREET' THEN ' ST' WHEN ' AVENUE' THEN ' AVE'
        WHEN ' ROAD' THEN ' RD' WHEN ' DRIVE' THEN ' DR'
        WHEN ' BOULEVARD' THEN ' BLVD' WHEN ' PLACE' THEN ' PL'
        WHEN ' LANE' THEN ' LN' WHEN ' COURT' THEN ' CT'
        ELSE coalesce(substring(street FROM ' [A-Z]+$'),'') END)
    FROM cleaned
$$;
CREATE INDEX metrolist_ma_address ON properties (upper(btrim(city)),metrolist_street(address))
    WHERE state='MA';

CREATE TABLE metrolist_opportunities (
    id text PRIMARY KEY,
    property_id bigint NOT NULL REFERENCES properties ON DELETE CASCADE,
    street text NOT NULL,
    city text NOT NULL,
    kind text NOT NULL CHECK(kind IN ('first','lottery','waitlist')),
    url text NOT NULL CHECK(url LIKE 'https://www.boston.gov/metrolist/search/housing/%'),
    listed_on date NOT NULL,
    deadline date CHECK(deadline >= listed_on),
    checked_at timestamptz NOT NULL DEFAULT now(),
    units jsonb NOT NULL CHECK(jsonb_typeof(units)='array' AND jsonb_array_length(units)>0)
);
CREATE INDEX metrolist_by_property ON metrolist_opportunities(property_id);
CREATE TABLE metrolist_refresh (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    next_due timestamptz NOT NULL DEFAULT '-infinity'
);
INSERT INTO metrolist_refresh DEFAULT VALUES;

-- A later address edit, a new duplicate, or a missed refresh invalidates the
-- publication immediately, even before the next reconciliation runs.
CREATE VIEW current_metrolist_opportunities AS
SELECT m.id,m.property_id,m.kind,m.url,m.listed_on,m.deadline,m.checked_at,m.units
FROM metrolist_opportunities m JOIN properties p ON p.id=m.property_id
WHERE m.checked_at > now()-interval '30 hours'
    AND m.listed_on <= (now() AT TIME ZONE 'America/New_York')::date
    AND (m.deadline IS NULL OR m.deadline >= (now() AT TIME ZONE 'America/New_York')::date)
    AND p.state='MA' AND upper(btrim(p.city))=m.city AND metrolist_street(p.address)=m.street
    AND NOT EXISTS (SELECT FROM properties other WHERE other.state='MA'
          AND upper(btrim(other.city))=m.city AND metrolist_street(other.address)=m.street
          AND other.id<>m.property_id);
