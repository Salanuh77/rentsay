ALTER TABLE landlords ADD COLUMN discovery_group smallint GENERATED ALWAYS AS (
 CASE WHEN kind='individual' THEN 0
      WHEN kind IN ('corporation','LLC','management organization') THEN 1
      WHEN kind='housing authority' THEN 2 ELSE 3 END
) STORED;
CREATE INDEX landlord_discovery_order ON landlords(discovery_group,id);
