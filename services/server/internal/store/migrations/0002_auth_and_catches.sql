-- 0002_auth_and_catches: accounts and catch records for Phase 4.
-- Assumes users and catch_records are empty: no code wrote them before Phase 4.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM catch_records) THEN
    RAISE EXCEPTION '0002_auth_and_catches requires empty users and catch_records';
  END IF;
END $$;

ALTER TABLE users
  ADD COLUMN username      text    NOT NULL CHECK (username ~ '^[a-z][a-z0-9_]{2,19}$'),
  ADD COLUMN password_hash text    NOT NULL CHECK (password_hash LIKE '$argon2id$%'),
  ADD COLUMN session_epoch integer NOT NULL DEFAULT 0 CHECK (session_epoch >= 0);
ALTER TABLE users ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE catch_records RENAME COLUMN weight TO weight_g;
ALTER TABLE catch_records DROP COLUMN length;
ALTER TABLE catch_records
  ADD COLUMN catch_id uuid NOT NULL,
  ADD COLUMN line_id  text NOT NULL CHECK (line_id <> ''),
  ADD COLUMN hook_id  text NOT NULL CHECK (hook_id <> '');
ALTER TABLE catch_records ADD CONSTRAINT catch_records_catch_id_key UNIQUE (catch_id);
ALTER TABLE catch_records DROP CONSTRAINT catch_records_validation_status_check;
ALTER TABLE catch_records ADD CONSTRAINT catch_records_validation_status_check CHECK (validation_status = 'validated');
