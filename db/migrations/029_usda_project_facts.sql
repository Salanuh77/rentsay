-- Project-wide statistics from the dated USDA release. No unit or asking-price rows.
CREATE TABLE usda_project_facts (
 project_id text PRIMARY KEY CHECK (project_id ~ '^[0-9]{9}$'),
 source_id text NOT NULL REFERENCES sources,
 property_id bigint NOT NULL REFERENCES properties,
 state text NOT NULL CHECK (state ~ '^[A-Z]{2}$'),
 report_date date NOT NULL,
 project_name text NOT NULL,
 total_units integer NOT NULL CHECK(total_units>0),
 vacant_units integer CHECK(vacant_units BETWEEN 0 AND total_units),
 unit_mix jsonb NOT NULL CHECK(jsonb_typeof(unit_mix)='array'),
 FOREIGN KEY (source_id,project_id) REFERENCES source_records(source_id,external_id) ON DELETE CASCADE
);
CREATE INDEX usda_projects_property ON usda_project_facts(property_id,project_id);
CREATE INDEX usda_reported_vacancies ON usda_project_facts(property_id) WHERE vacant_units>0;
CREATE INDEX usda_reported_vacancies_state ON usda_project_facts(state,property_id) WHERE vacant_units>0;
