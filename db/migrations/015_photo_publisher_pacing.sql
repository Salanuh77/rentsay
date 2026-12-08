CREATE TABLE photo_publisher_pacing (
 host text PRIMARY KEY,
 next_slot timestamptz NOT NULL DEFAULT now()
);
INSERT INTO photo_publisher_pacing(host) VALUES ('commons.wikimedia.org');
