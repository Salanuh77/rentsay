ALTER TABLE accounts ADD COLUMN email text,
 ADD COLUMN email_verified_at timestamptz,
 ADD COLUMN verification_required boolean NOT NULL DEFAULT false,
 ADD COLUMN google_subject text UNIQUE,
 ALTER COLUMN password_hash DROP NOT NULL,
 ADD CHECK(password_hash IS NOT NULL OR google_subject IS NOT NULL),
 ADD CHECK(email_verified_at IS NULL OR email IS NOT NULL);
CREATE UNIQUE INDEX verified_account_email ON accounts(lower(email)) WHERE email_verified_at IS NOT NULL;

CREATE TABLE auth_email_challenges(
 account_id bigint PRIMARY KEY REFERENCES accounts ON DELETE CASCADE,
 email text NOT NULL, digest bytea UNIQUE, created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '24 hours',
 sent_at timestamptz, due timestamptz NOT NULL DEFAULT now(), attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX auth_delivery_due ON auth_email_challenges(due) WHERE sent_at IS NULL;
CREATE TABLE auth_google_attempts(
 state_digest bytea PRIMARY KEY, browser_digest bytea NOT NULL, nonce text NOT NULL, verifier text NOT NULL,
 expires_at timestamptz NOT NULL DEFAULT now()+interval '10 minutes'
);
CREATE INDEX auth_google_expiration ON auth_google_attempts(expires_at);
