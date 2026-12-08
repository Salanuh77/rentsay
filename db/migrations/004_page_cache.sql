CREATE TABLE ingestion_pages(
 source_id text REFERENCES sources, cursor_id bigint, mapping text NOT NULL,
 etag text NOT NULL,last_modified text NOT NULL,page jsonb NOT NULL,seen_run bigint NOT NULL,
 PRIMARY KEY(source_id,cursor_id)
);
