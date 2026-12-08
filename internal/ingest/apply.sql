INSERT INTO properties(identity_key,address,city,state,zip,point)
SELECT DISTINCT ON (property) property,address,city,state,zip,
 CASE WHEN lat IS NOT NULL AND lon IS NOT NULL THEN ST_SetSRID(ST_MakePoint(lon,lat),4326)::geography END
FROM stage ORDER BY property,external
ON CONFLICT(identity_key) DO UPDATE SET address=excluded.address,city=excluded.city,state=excluded.state,zip=excluded.zip,point=excluded.point,updated_at=now()
WHERE (properties.address,properties.city,properties.state,properties.zip,properties.point::geometry) IS DISTINCT FROM
(excluded.address,excluded.city,excluded.state,excluded.zip,excluded.point::geometry);

INSERT INTO landlords(identity_key,name,kind)
SELECT DISTINCT ON (identity_key) identity_key,name,kind FROM stage WHERE identity_key<>'' ORDER BY identity_key,external
ON CONFLICT(identity_key) DO UPDATE SET name=excluded.name WHERE landlords.name<>excluded.name;

UPDATE relationships r SET withdrawn_at=now() FROM stage s
WHERE r.source_id=s.source AND r.external_id=s.external AND r.withdrawn_at IS NULL
 AND NOT EXISTS(SELECT FROM landlords l WHERE l.id=r.landlord_id AND l.identity_key=s.identity_key AND r.role=s.role);

INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
SELECT l.id,p.id,s.source,s.external,s.role,'documented',CASE WHEN s.identity_key LIKE 'hud-authority:%' THEN 1 ELSE 0.8 END
FROM stage s JOIN landlords l ON l.identity_key=s.identity_key JOIN properties p ON p.identity_key=s.property
ON CONFLICT(source_id,external_id,role) WHERE withdrawn_at IS NULL DO UPDATE SET observed_at=now();

INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run)
SELECT s.source,s.external,p.id,s.hash,s.generation FROM stage s JOIN properties p ON p.identity_key=s.property
ON CONFLICT(source_id,external_id) DO UPDATE SET property_id=excluded.property_id,hash=excluded.hash,seen_run=excluded.seen_run;

INSERT INTO rental_registrations(source_id,registration,property_id,expires)
SELECT s.source,s.registration,p.id,nullif(s.expires,'')::date
FROM stage s JOIN properties p ON p.identity_key=s.property WHERE s.registration<>''
ON CONFLICT(source_id,registration) DO UPDATE SET property_id=excluded.property_id,expires=excluded.expires;
