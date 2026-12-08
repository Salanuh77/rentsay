-- Existing foreign keys keep their original target OID and stable numeric IDs.
-- The source identity is the partition key so bulk ON CONFLICT(identity_key)
-- imports remain atomic even when workers from different states run together.
LOCK TABLE landlords IN ACCESS EXCLUSIVE MODE;
ALTER TABLE landlords RENAME TO landlord_ids;
CREATE TABLE landlords (LIKE landlord_ids INCLUDING DEFAULTS INCLUDING IDENTITY
    INCLUDING GENERATED INCLUDING CONSTRAINTS, PRIMARY KEY(identity_key),
    UNIQUE(identity_key,id)) PARTITION BY HASH(identity_key);
DO $$
BEGIN
    FOR part IN 0..7 LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF landlords FOR VALUES WITH (MODULUS 8, REMAINDER %s)',
                       'landlords_p' || part, part);
    END LOOP;
END $$;
INSERT INTO landlords(id,identity_key,name,kind,rating_sum,review_count,created_at)
OVERRIDING SYSTEM VALUE
SELECT id,identity_key,name,kind,rating_sum,review_count,created_at FROM landlord_ids;
DO $$
DECLARE last_id bigint;
BEGIN
    SELECT greatest(max(id), pg_sequence_last_value(pg_get_serial_sequence('landlord_ids','id')::regclass))
      INTO last_id FROM landlord_ids;
    IF last_id IS NOT NULL THEN
        PERFORM setval(pg_get_serial_sequence('landlords','id'),last_id,true);
    END IF;
END $$;
CREATE INDEX landlord_partition_id ON landlords(id);
CREATE INDEX landlord_partition_name ON landlords USING gin(lower(name) gin_trgm_ops);
CREATE INDEX landlord_partition_fts ON landlords USING gin(to_tsvector('simple',name));
CREATE INDEX landlord_partition_discovery ON landlords(discovery_group,id);
CREATE OR REPLACE VIEW directory_landlords AS
SELECT * FROM landlords WHERE identity_key NOT LIKE 'nyc-hpd:contact:%' OR hpd_discloses_name(name);
ALTER TABLE landlord_ids DROP COLUMN discovery_group, DROP COLUMN name,
    DROP COLUMN kind, DROP COLUMN rating_sum, DROP COLUMN review_count, DROP COLUMN created_at;
ALTER TABLE landlord_ids ADD CONSTRAINT landlord_identity_profile
    FOREIGN KEY(identity_key,id) REFERENCES landlords(identity_key,id) ON UPDATE CASCADE ON DELETE CASCADE;
CREATE FUNCTION register_landlord_id() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
    INSERT INTO landlord_ids(id,identity_key) OVERRIDING SYSTEM VALUE VALUES(NEW.id,NEW.identity_key);
    RETURN NULL;
END $$;
CREATE TRIGGER register_landlord_id AFTER INSERT ON landlords
FOR EACH ROW EXECUTE FUNCTION register_landlord_id();
ANALYZE landlords;
