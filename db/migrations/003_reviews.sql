CREATE TABLE accounts(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, handle text UNIQUE NOT NULL,password_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE sessions(digest bytea PRIMARY KEY,account_id bigint NOT NULL REFERENCES accounts,expires timestamptz NOT NULL);
CREATE INDEX sessions_expiry ON sessions(expires);
CREATE TABLE review_categories(slug text PRIMARY KEY);
INSERT INTO review_categories VALUES ('responsiveness'),('maintenance'),('communication'),('deposit'),('rent_increases'),('condition'),('professionalism'),('privacy'),('lease_transparency'),('overall_experience');
CREATE TABLE reviews(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,landlord_id bigint NOT NULL REFERENCES landlords,account_id bigint NOT NULL REFERENCES accounts,
 property_id bigint REFERENCES properties, start_month date NOT NULL,end_month date NOT NULL CHECK(end_month>=start_month),
 rating int NOT NULL CHECK(rating BETWEEN 1 AND 5), would_rent_again boolean NOT NULL,body text NOT NULL CHECK(char_length(body) BETWEEN 30 AND 3000),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','published','rejected')),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(landlord_id,account_id,start_month)
);
CREATE INDEX review_profile ON reviews(landlord_id,id DESC) WHERE status='published';
CREATE TABLE review_scores(review_id bigint REFERENCES reviews ON DELETE CASCADE, category text REFERENCES review_categories, score int NOT NULL CHECK(score BETWEEN 1 AND 5),PRIMARY KEY(review_id,category));
CREATE FUNCTION update_rating() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP <> 'INSERT' AND OLD.status='published' THEN UPDATE landlords SET rating_sum=rating_sum-OLD.rating,review_count=review_count-1 WHERE id=OLD.landlord_id; END IF;
 IF TG_OP <> 'DELETE' AND NEW.status='published' THEN UPDATE landlords SET rating_sum=rating_sum+NEW.rating,review_count=review_count+1 WHERE id=NEW.landlord_id; END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER aggregate_ratings AFTER INSERT OR UPDATE OR DELETE ON reviews FOR EACH ROW EXECUTE FUNCTION update_rating();
CREATE TABLE verified_representatives(account_id bigint REFERENCES accounts,landlord_id bigint REFERENCES landlords,PRIMARY KEY(account_id,landlord_id));
CREATE TABLE landlord_responses(review_id bigint PRIMARY KEY REFERENCES reviews,account_id bigint NOT NULL REFERENCES accounts,body text NOT NULL,status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','published','rejected')));
CREATE TABLE verification_records(review_id bigint PRIMARY KEY REFERENCES reviews, method text NOT NULL, private_object_key text UNIQUE, verified boolean NOT NULL DEFAULT false);
CREATE TABLE moderation_reports(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, account_id bigint NOT NULL REFERENCES accounts, kind text NOT NULL CHECK(kind IN ('report','correction','profile','dispute')), landlord_id bigint REFERENCES landlords, review_id bigint REFERENCES reviews, details text NOT NULL, status text NOT NULL DEFAULT 'open' CHECK(status IN ('open','resolved','declined')),created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE entity_candidates(left_id bigint REFERENCES landlords,right_id bigint REFERENCES landlords,confidence real NOT NULL CHECK(confidence BETWEEN 0 AND 1),reason text NOT NULL, status text NOT NULL DEFAULT 'pending',PRIMARY KEY(left_id,right_id),CHECK(left_id<right_id));
CREATE TABLE moderation_audit(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,operation text NOT NULL, target bigint NOT NULL,reason text NOT NULL,created_at timestamptz DEFAULT now());
CREATE TABLE rate_buckets(key text PRIMARY KEY,started timestamptz NOT NULL, hits int NOT NULL);
