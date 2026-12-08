-- An HPD contact marked as an individual may still have its name withheld.
-- Keep the original landlord and review IDs available to moderation.
CREATE FUNCTION hpd_discloses_name(value text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
 SELECT btrim(value) <> ''
 AND btrim(value) !~ '^[[:digit:][:punct:][:space:]]+$'
 AND upper(btrim(value)) !~ '(^| )([#?*]+|UNKNOWN|REDACTED|UNAVAILABLE|ANONYMOUS|N/A|NOT (PROVIDED|AVAILABLE|DISCLOSED))$'
 AND upper(btrim(value)) !~ '^([#?*]+|UNKNOWN|REDACTED|UNAVAILABLE|ANONYMOUS|N/A|NOT (PROVIDED|AVAILABLE|DISCLOSED))( |$)'
 AND upper(btrim(value)) NOT IN ('NULL NULL','NONE NONE')
$$;

CREATE VIEW directory_landlords AS
SELECT * FROM landlords WHERE identity_key NOT LIKE 'nyc-hpd:contact:%' OR hpd_discloses_name(name);

UPDATE sources s SET imported=(SELECT count(*) FROM relationships r JOIN directory_landlords l ON l.id=r.landlord_id
 WHERE r.source_id=s.id AND r.withdrawn_at IS NULL) WHERE s.id='NY/nyc-hpd-individual-owners';
