-- A tax assessment describes a parcel. Only an unambiguous rental address
-- match attaches the assessment to a property on the public directory.
CREATE TABLE ma_apartment_assessments (
    town_id integer NOT NULL,
    loc_id text NOT NULL,
    assessor_id text NOT NULL,
    fiscal_year integer NOT NULL,
    use_code text NOT NULL,
    street text NOT NULL,
    city text NOT NULL,
    zip text NOT NULL,
    year_built integer,
    building_sqft bigint,
    units integer,
    observed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(town_id,loc_id,assessor_id)
);
CREATE TABLE ma_rental_assessments (
    property_id bigint PRIMARY KEY REFERENCES properties ON DELETE CASCADE,
    town_id integer NOT NULL,
    loc_id text NOT NULL,
    assessor_id text NOT NULL,
    FOREIGN KEY(town_id,loc_id,assessor_id) REFERENCES ma_apartment_assessments ON DELETE CASCADE
);
