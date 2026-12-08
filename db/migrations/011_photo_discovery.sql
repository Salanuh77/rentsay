CREATE TABLE photo_discovery_scans (
 publisher text PRIMARY KEY,
 generation bigint NOT NULL DEFAULT 1,
 continuation text NOT NULL DEFAULT '',
 last_completed timestamptz
);

CREATE TABLE photo_discovery_records (
 publisher text NOT NULL REFERENCES photo_discovery_scans,
 file_id bigint NOT NULL,
 file_title text NOT NULL,
 generation bigint NOT NULL,
 disposition text NOT NULL CHECK (disposition IN ('eligible','review','excluded')),
 reason text NOT NULL,
 candidate jsonb,
 CHECK ((disposition='eligible')=(candidate IS NOT NULL)),
 PRIMARY KEY(publisher,file_id)
);

CREATE INDEX photo_discovery_review ON photo_discovery_records(publisher,file_id) WHERE disposition='review';
