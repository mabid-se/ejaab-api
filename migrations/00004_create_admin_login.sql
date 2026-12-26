-- Admin login with an emailed code and an authenticator app (S1.4.1).

-- +goose Up

-- Everyone who can log in to the admin dashboard. Separate from accounts, so an
-- app login never gives admin access.
CREATE TABLE admin_users (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email          TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
    totp_key       BYTEA, -- authenticator key, encrypted. Empty until set up
    totp_last_step BIGINT NOT NULL DEFAULT 0, -- 30-second period of the last app code used
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ -- soft delete (DEC-076)
);

-- Logins between step 1 (emailed code) and step 2 (authenticator app). Rows are
-- deleted when the login succeeds, or after 24 hours.
CREATE TABLE admin_logins (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id     UUID NOT NULL REFERENCES admin_users (id),
    token_hash   BYTEA NOT NULL UNIQUE, -- scrambled, never the token itself
    new_totp_key BYTEA, -- encrypted. Only during the first setup
    wrong_tries  INTEGER NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_logins_admin_id ON admin_logins (admin_id);

-- One row per finished admin login.
CREATE TABLE admin_sessions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id   UUID NOT NULL REFERENCES admin_users (id),
    token_hash BYTEA NOT NULL UNIQUE, -- scrambled, never the token itself
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX admin_sessions_admin_id ON admin_sessions (admin_id);

-- Keeps app codes and admin codes apart. Existing codes are app codes.
ALTER TABLE login_codes ADD COLUMN for_admin BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
DELETE FROM login_codes WHERE for_admin; -- so none becomes an app code
ALTER TABLE login_codes DROP COLUMN for_admin;
DROP TABLE admin_sessions;
DROP TABLE admin_logins;
DROP TABLE admin_users;
