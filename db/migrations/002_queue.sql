CREATE TABLE ingestion_jobs(
 source_id text PRIMARY KEY REFERENCES sources, cursor_id bigint NOT NULL DEFAULT 0, generation bigint NOT NULL DEFAULT 1,
 attempts int NOT NULL DEFAULT 0, status text NOT NULL DEFAULT 'ready' CHECK(status IN ('ready','running','dead')),
 due timestamptz NOT NULL DEFAULT now(), lease_until timestamptz, token uuid, error text, etag text, last_modified text
);
CREATE INDEX ingestion_schedule ON ingestion_jobs(due) WHERE status <> 'dead';
