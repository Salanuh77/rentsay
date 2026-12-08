CREATE TABLE staff_mail_route(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 delivery_key text NOT NULL DEFAULT '',
 generation bigint NOT NULL DEFAULT 0
);
INSERT INTO staff_mail_route DEFAULT VALUES;
CREATE TABLE staff_mail_outbox(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), kind text NOT NULL, target_id bigint NOT NULL, generation bigint NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','sending','sent','dead','cancelled')),
 attempts int NOT NULL DEFAULT 0, due timestamptz NOT NULL DEFAULT now(), lease uuid,
 created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz, last_error text,
 UNIQUE(kind,target_id,generation)
);
CREATE INDEX staff_mail_due ON staff_mail_outbox(due) WHERE state IN('pending','sending');
CREATE FUNCTION queue_staff_mail() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO staff_mail_outbox(kind,target_id,generation)
 SELECT TG_ARGV[0],(to_jsonb(NEW)->>TG_ARGV[1])::bigint,r.generation
 FROM staff_mail_route r WHERE r.singleton AND r.delivery_key<>'';
 RETURN NULL;
END $$;
CREATE TRIGGER queue_review_mail AFTER INSERT ON reviews FOR EACH ROW WHEN(NEW.status='pending')
 EXECUTE FUNCTION queue_staff_mail('review','id');
CREATE TRIGGER queue_response_mail AFTER INSERT ON landlord_responses FOR EACH ROW WHEN(NEW.status='pending')
 EXECUTE FUNCTION queue_staff_mail('response','review_id');
CREATE TRIGGER queue_request_mail AFTER INSERT ON moderation_reports FOR EACH ROW WHEN(NEW.status='open')
 EXECUTE FUNCTION queue_staff_mail('request','id');
