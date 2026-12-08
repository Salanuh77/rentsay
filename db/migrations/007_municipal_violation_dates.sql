ALTER TABLE housing_violations
 ALTER COLUMN issued DROP NOT NULL,
 ADD COLUMN processed_on date,
 ADD COLUMN resolved_on date,
 ADD COLUMN source_status text,
 ADD COLUMN source_updated_at timestamptz,
 ADD COLUMN case_status text,
 ADD COLUMN source_case_id bigint,
 ADD COLUMN violation_code text,
 ADD CONSTRAINT violation_has_event_date CHECK (issued IS NOT NULL OR processed_on IS NOT NULL);
CREATE INDEX violation_processed_window ON housing_violations(source_id,processed_on) WHERE processed_on IS NOT NULL;
