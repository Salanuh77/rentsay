CREATE TABLE property_categories (slug text PRIMARY KEY);
INSERT INTO property_categories VALUES ('noise'),('pests'),('heating_cooling'),('plumbing'),('safety'),('common_areas'),('accessibility'),('condition');

-- Composite FK binds each physical-property rating to the exact property reviewed.
ALTER TABLE reviews ADD CONSTRAINT reviews_id_property_unique UNIQUE(id,property_id);
CREATE TABLE property_review_scores(
 review_id bigint NOT NULL,
 property_id bigint NOT NULL REFERENCES properties,
 category text NOT NULL REFERENCES property_categories,
 score smallint NOT NULL CHECK (score BETWEEN 1 AND 5),
 PRIMARY KEY(review_id,category),
 FOREIGN KEY(review_id,property_id) REFERENCES reviews(id,property_id) ON DELETE CASCADE
);
CREATE INDEX property_score_summary ON property_review_scores(property_id,category,review_id);

CREATE TABLE directory_submissions(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 account_id bigint NOT NULL REFERENCES accounts,
 fingerprint bytea NOT NULL,
 proposal jsonb NOT NULL CHECK(jsonb_typeof(proposal)='object'),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
 landlord_id bigint REFERENCES landlords, property_id bigint REFERENCES properties,
 relationship_id bigint REFERENCES relationships, reason text, created_at timestamptz NOT NULL DEFAULT now(), decided_at timestamptz,
 UNIQUE(account_id,fingerprint),
 CHECK ((status='pending')=(decided_at IS NULL)),
 CHECK (status<>'approved' OR landlord_id IS NOT NULL OR property_id IS NOT NULL)
);
CREATE INDEX submission_queue ON directory_submissions(id) WHERE status='pending';
CREATE INDEX approved_property_submissions ON directory_submissions(property_id,id) WHERE status='approved';
CREATE INDEX approved_landlord_submissions ON directory_submissions(landlord_id,id) WHERE status='approved';
CREATE INDEX approved_relationship_submissions ON directory_submissions(relationship_id) WHERE status='approved';
CREATE TRIGGER queue_submission_mail AFTER INSERT ON directory_submissions FOR EACH ROW WHEN(NEW.status='pending')
 EXECUTE FUNCTION queue_staff_mail('submission','id');
