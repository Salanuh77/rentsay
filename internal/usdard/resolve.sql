-- Serialize cross-source address matching after fetching, while publication remains atomic.
SELECT pg_advisory_xact_lock(hashtextextended('catalog:site-reconciliation',0));
ANALYZE usda_in;
CREATE TEMP TABLE usda_sites ON COMMIT DROP AS
SELECT i.*,atlas_site_street(address) AS street,upper(city) AS muni,state||'/usda-rd-active-rentals' AS source FROM usda_in i;
CREATE INDEX ON usda_sites(state,zip,street,muni);
ANALYZE usda_sites;
CREATE TEMP TABLE usda_existing ON COMMIT DROP AS
SELECT p.id,p.identity_key,p.state,p.zip,upper(p.city) AS muni,atlas_site_street(p.address) AS street
FROM properties p JOIN (SELECT DISTINCT state,zip FROM usda_sites) z ON p.state=z.state AND p.zip=z.zip;
CREATE INDEX ON usda_existing(state,zip,muni,street);
ANALYZE usda_existing;

CREATE TEMP TABLE usda_matches ON COMMIT DROP AS
SELECT i.project,coalesce(old.property_id,exact.id) AS existing,
 (old.property_id IS NOT NULL AND NOT EXISTS(SELECT FROM usda_existing p WHERE p.id=old.property_id AND p.state=i.state AND p.zip=i.zip AND p.muni=i.muni AND p.street=i.street))
 OR (old.property_id IS NULL AND (exact.matches>1 OR siblings.projects>1)) AS ambiguous
FROM usda_sites i LEFT JOIN source_records old ON old.source_id=i.source AND old.external_id=i.project
JOIN (SELECT state,zip,muni,street,count(*) AS projects FROM usda_sites GROUP BY state,zip,muni,street) siblings
 ON (siblings.state,siblings.zip,siblings.muni,siblings.street)=(i.state,i.zip,i.muni,i.street)
LEFT JOIN LATERAL (SELECT count(*) AS matches,CASE WHEN count(*)=1 THEN min(p.id) END AS id FROM usda_existing p
 WHERE (p.state,p.zip,p.muni,p.street)=(i.state,i.zip,i.muni,i.street)) exact ON true;

INSERT INTO properties(identity_key,address,city,state,zip,point)
SELECT 'usda-rd:project:'||i.project,i.address,i.city,i.state,i.zip,
 CASE WHEN i.lat IS NOT NULL AND i.lon IS NOT NULL THEN ST_SetSRID(ST_MakePoint(i.lon,i.lat),4326)::geography END
FROM usda_sites i JOIN usda_matches m USING(project) WHERE m.existing IS NULL AND NOT m.ambiguous
ON CONFLICT(identity_key) DO NOTHING;
CREATE TEMP TABLE usda_resolved ON COMMIT DROP AS SELECT i.*,coalesce(m.existing,p.id) AS property_id
FROM usda_sites i JOIN usda_matches m USING(project)
LEFT JOIN properties p ON p.identity_key='usda-rd:project:'||i.project WHERE NOT m.ambiguous;
CREATE UNIQUE INDEX ON usda_resolved(project);
ANALYZE usda_resolved;

UPDATE properties p SET point=ST_SetSRID(ST_MakePoint(x.lon,x.lat),4326)::geography,updated_at=now()
FROM usda_resolved x WHERE p.id=x.property_id AND x.lat IS NOT NULL AND x.lon IS NOT NULL
AND (p.point IS NULL OR p.identity_key='usda-rd:project:'||x.project)
AND p.point::geometry IS DISTINCT FROM ST_SetSRID(ST_MakePoint(x.lon,x.lat),4326);

INSERT INTO landlords(identity_key,name,kind)
SELECT manager_key,manager,kind FROM usda_resolved WHERE manager_key<>'' ORDER BY manager_key
ON CONFLICT(identity_key) DO UPDATE SET name=excluded.name,kind=excluded.kind WHERE (landlords.name,landlords.kind) IS DISTINCT FROM (excluded.name,excluded.kind);

UPDATE relationships r SET withdrawn_at=now() FROM sources s WHERE s.id=r.source_id AND s.feed='usda-rd-active-rentals' AND r.withdrawn_at IS NULL
AND NOT EXISTS(SELECT FROM usda_resolved x JOIN landlords l ON l.identity_key=x.manager_key
 WHERE x.source=r.source_id AND x.project=r.external_id AND x.property_id=r.property_id AND l.id=r.landlord_id);
INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
SELECT l.id,x.property_id,x.source,x.project,'manager','documented',1 FROM usda_resolved x JOIN landlords l ON l.identity_key=x.manager_key
ON CONFLICT(source_id,external_id,role) WHERE withdrawn_at IS NULL DO NOTHING;

INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run)
SELECT source,project,property_id,md5(concat_ws('|',project,address,city,state,zip,manager_key)),1 FROM usda_resolved
ON CONFLICT(source_id,external_id) DO UPDATE SET hash=excluded.hash WHERE source_records.hash<>excluded.hash;
-- Only retain the current dated report at a still-resolved source and address.
DELETE FROM usda_project_facts f WHERE NOT EXISTS (
 SELECT 1 FROM usda_resolved x WHERE (x.project,x.source,x.property_id)=(f.project_id,f.source_id,f.property_id));
INSERT INTO usda_project_facts(project_id,source_id,property_id,state,report_date,project_name,total_units,vacant_units,unit_mix)
SELECT project,source,property_id,state,report_date,project_name,total_units,vacant_units,unit_mix FROM usda_resolved
ON CONFLICT(project_id) DO UPDATE SET report_date=excluded.report_date,project_name=excluded.project_name,
 total_units=excluded.total_units,vacant_units=excluded.vacant_units,unit_mix=excluded.unit_mix
WHERE (usda_project_facts.report_date,usda_project_facts.project_name,usda_project_facts.total_units,usda_project_facts.vacant_units,usda_project_facts.unit_mix)
 IS DISTINCT FROM (excluded.report_date,excluded.project_name,excluded.total_units,excluded.vacant_units,excluded.unit_mix);
UPDATE sources s SET imported=(SELECT count(*) FROM usda_resolved x WHERE x.source=s.id),last_success=now()
WHERE s.feed='usda-rd-active-rentals';
