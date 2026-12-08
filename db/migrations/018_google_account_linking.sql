-- Sessions from before provider linking require a fresh password sign-in.
ALTER TABLE sessions ADD COLUMN authenticated_at timestamptz;
ALTER TABLE sessions ALTER COLUMN authenticated_at SET DEFAULT now();
ALTER TABLE auth_google_attempts ADD COLUMN link_session bytea REFERENCES sessions(digest) ON DELETE CASCADE;
