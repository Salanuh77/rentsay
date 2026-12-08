ALTER TABLE rental_listings ADD COLUMN external_id text;
ALTER TABLE rental_listings ADD UNIQUE(source_id,external_id);
