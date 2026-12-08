-- House numbers, ranges, directional prefixes and unit designators remain significant.
CREATE OR REPLACE FUNCTION pg_temp.boston_street(v text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
 SELECT regexp_replace(regexp_replace(regexp_replace(regexp_replace(regexp_replace(
        regexp_replace(regexp_replace(regexp_replace(lower(btrim(v)), '[[:space:]]+', ' ', 'g'),
        ' street$',' st'),' avenue$',' ave'),' road$',' rd'),' drive$',' dr'),' place$',' pl'),' lane$',' ln'),' terrace$',' ter')
$$;

CREATE TEMP TABLE boston_parcels ON COMMIT DROP AS
SELECT i.*,pg_temp.boston_street(address) AS street,CASE WHEN shape<>'' THEN ST_PointOnSurface(ST_GeomFromGeoJSON(shape)) END AS marker
FROM boston_in i;
CREATE TEMP TABLE boston_existing ON COMMIT DROP AS
SELECT id, zip,upper(city) AS city,pg_temp.boston_street(address) AS street FROM properties WHERE state='MA';
CREATE INDEX ON boston_existing(zip,street);
CREATE INDEX ON boston_parcels(zip,street);
ANALYZE boston_existing;
ANALYZE boston_parcels;

CREATE TEMP TABLE boston_matches ON COMMIT DROP AS
SELECT i.pid,coalesce(previous.property_id,own.id,exact.id) AS existing,
       previous.property_id IS NULL AND own.id IS NULL AND (exact.matches>1 OR siblings.parcels>1) AS ambiguous
FROM boston_parcels i
LEFT JOIN source_records previous ON previous.source_id='MA/boston-assessed-apartments' AND previous.external_id=i.pid
LEFT JOIN properties own ON own.identity_key='boston:parcel:'||i.pid
JOIN (SELECT zip,street,count(*) AS parcels FROM boston_parcels GROUP BY zip,street) siblings ON siblings.zip=i.zip AND siblings.street=i.street
LEFT JOIN LATERAL (SELECT count(*) AS matches,CASE WHEN count(*)=1 THEN min(p.id) END AS id
  FROM boston_existing p WHERE p.zip=i.zip AND p.street=i.street AND p.city IN ('BOSTON',upper(i.postal_city))) exact ON true;

INSERT INTO properties(identity_key,address,city,state,zip,point)
SELECT 'boston:parcel:'||i.pid,i.address,'Boston','MA',i.zip,
 CASE WHEN ST_X(i.marker) BETWEEN -71.21 AND -70.88 AND ST_Y(i.marker) BETWEEN 42.21 AND 42.41 THEN i.marker::geography END
FROM boston_parcels i JOIN boston_matches m USING(pid) WHERE m.existing IS NULL AND NOT m.ambiguous
ON CONFLICT(identity_key) DO NOTHING;

CREATE TEMP TABLE boston_resolved ON COMMIT DROP AS
SELECT i.*,coalesce(m.existing,p.id) AS property_id FROM boston_parcels i JOIN boston_matches m USING(pid)
LEFT JOIN properties p ON p.identity_key='boston:parcel:'||i.pid WHERE NOT m.ambiguous;
CREATE UNIQUE INDEX ON boston_resolved(pid);

UPDATE properties p SET address=x.address,zip=x.zip,city='Boston',updated_at=now() FROM boston_resolved x
WHERE p.id=x.property_id AND p.identity_key='boston:parcel:'||x.pid AND (p.address,p.zip,p.city) IS DISTINCT FROM (x.address,x.zip,'Boston');
UPDATE properties p SET point=x.marker::geography,updated_at=now() FROM boston_resolved x
WHERE p.id=x.property_id AND (p.point IS NULL OR p.identity_key='boston:parcel:'||x.pid)
AND ST_X(x.marker) BETWEEN -71.21 AND -70.88 AND ST_Y(x.marker) BETWEEN 42.21 AND 42.41
AND p.point::geometry IS DISTINCT FROM x.marker;

INSERT INTO landlords(identity_key,name,kind)
SELECT owner_key,owner_name,'recorded owner' FROM boston_resolved WHERE owner_key<>'' ORDER BY owner_key
ON CONFLICT(identity_key) DO UPDATE SET name=excluded.name WHERE landlords.name<>excluded.name;

UPDATE relationships r SET withdrawn_at=now() WHERE r.source_id='MA/boston-assessed-apartments' AND r.withdrawn_at IS NULL
AND NOT EXISTS(SELECT FROM boston_resolved x JOIN landlords l ON l.identity_key=x.owner_key
 WHERE x.pid=r.external_id AND x.property_id=r.property_id AND l.id=r.landlord_id);
INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
SELECT l.id,x.property_id,'MA/boston-assessed-apartments',x.pid,'recorded owner','documented',1
FROM boston_resolved x JOIN landlords l ON l.identity_key=x.owner_key
ON CONFLICT(source_id,external_id,role) WHERE withdrawn_at IS NULL DO NOTHING;

INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run)
SELECT 'MA/boston-assessed-apartments',pid,property_id,md5(concat_ws('|',pid,address,zip,owner_key)),1 FROM boston_resolved
ON CONFLICT(source_id,external_id) DO UPDATE SET hash=excluded.hash WHERE source_records.hash<>excluded.hash;
