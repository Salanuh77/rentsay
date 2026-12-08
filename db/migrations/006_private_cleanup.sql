CREATE TABLE evidence_cleanup(
 object_key text PRIMARY KEY, due timestamptz NOT NULL, attempts int NOT NULL DEFAULT 0
);
CREATE INDEX evidence_cleanup_due ON evidence_cleanup(due);
