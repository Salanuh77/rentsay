-- Keep the entire house number (including Queens hyphens), direction, unit,
-- street name and ZIP. Remove ordinal suffixes only on numbered streets.
CREATE FUNCTION ny_rental_street(input text) RETURNS text
LANGUAGE SQL IMMUTABLE STRICT PARALLEL SAFE
    RETURN regexp_replace(regexp_replace(regexp_replace(metrolist_street(input),
      ' ([0-9]+)(ST|ND|RD|TH) (ST|AVE|RD|DR|BLVD|PL|LN|CT)$',' \1 \3'),
      '^([^ ]+) E[.]? ', '\1 EAST '), '^([^ ]+) W[.]? ', '\1 WEST ')
;
CREATE INDEX ny_rental_address ON properties (zip,ny_rental_street(address)) WHERE state='NY';

CREATE TABLE ny_rental_opportunities (
    id text PRIMARY KEY CHECK(id ~ '^nyc:[1-9][0-9]*:[1-9][0-9]*$'),
    property_id bigint REFERENCES properties ON DELETE SET NULL,
    address text NOT NULL CHECK(length(address) BETWEEN 3 AND 200),
    city text NOT NULL CHECK(length(city) BETWEEN 1 AND 100),
    zip text NOT NULL CHECK(zip ~ '^[0-9]{5}$'),
    deadline date NOT NULL,
    checked_at timestamptz NOT NULL DEFAULT now(),
    units jsonb NOT NULL CHECK(jsonb_typeof(units)='array' AND jsonb_array_length(units)>0),
    income_restricted boolean
);
CREATE INDEX ny_rental_by_property ON ny_rental_opportunities(property_id);
CREATE TABLE ny_rental_refresh (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    next_due timestamptz NOT NULL DEFAULT '-infinity',
    lease_until timestamptz
);
INSERT INTO ny_rental_refresh DEFAULT VALUES;

-- A valid lottery can remain discoverable when the directory has no unique
-- matching property. Relationship evidence comes exclusively from RentSay.
CREATE VIEW current_ny_rental_opportunities AS
SELECT n.id,p.id AS property_id,'lottery'::text kind,
       'https://housingconnect.nyc.gov/PublicWeb/details/'||split_part(n.id,':',2) AS url,
       NULL::date listed_on,n.deadline,n.checked_at,n.units,n.address,n.city,'NY'::text state,
       coalesce((
         SELECT jsonb_agg(to_jsonb(person) ORDER BY person.name,person.id,person.role)
         FROM (
           SELECT DISTINCT l.id,l.name,x.role
           FROM relationships x JOIN sources s ON s.id=x.source_id AND s.enabled JOIN directory_landlords l ON l.id=x.landlord_id
           WHERE x.property_id=p.id AND x.verification IN ('verified','documented')
             AND x.role IN ('manager','owner','landlord','housing authority')
             AND x.withdrawn_at IS NULL
             AND (x.effective_from IS NULL OR x.effective_from<=current_date)
             AND (x.effective_to IS NULL OR x.effective_to>=current_date)
         ) person
       ),'[]'::jsonb) landlords,'NYC Housing Connect'::text source_title,n.income_restricted
FROM ny_rental_opportunities n
LEFT JOIN properties p ON p.id=n.property_id AND p.state='NY' AND p.zip=n.zip
    AND ny_rental_street(p.address)=ny_rental_street(n.address)
    AND NOT EXISTS (SELECT FROM properties other WHERE other.state='NY' AND other.zip=n.zip
          AND ny_rental_street(other.address)=ny_rental_street(n.address) AND other.id<>n.property_id)
WHERE n.checked_at > now()-interval '12 hours' AND n.checked_at<=now()
  AND n.deadline >= (now() AT TIME ZONE 'America/New_York')::date;
