CREATE TABLE sponsorship_inquiries (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 business_name text NOT NULL, email text NOT NULL, city text NOT NULL,
 state char(2) NOT NULL, website text NOT NULL, note text NOT NULL,
 received_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sponsorships (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 inquiry_id bigint NOT NULL REFERENCES sponsorship_inquiries,
 business_name text NOT NULL, website text NOT NULL, city text NOT NULL, state char(2) NOT NULL,
 invoice_ref text NOT NULL, paid_cents integer NOT NULL CHECK (paid_cents > 0),
 starts_on date NOT NULL, ends_on date NOT NULL CHECK (ends_on >= starts_on),
 stopped_at timestamptz, outbound_visits bigint NOT NULL DEFAULT 0,
 UNIQUE(invoice_ref,state,city)
);
CREATE INDEX sponsorships_area ON sponsorships(state,lower(city),ends_on) WHERE stopped_at IS NULL;
