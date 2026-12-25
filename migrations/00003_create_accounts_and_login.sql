-- Sign-up and login with an emailed code (S1.2.1).

-- +goose Up

-- Everyone who can log in to the app.
CREATE TABLE accounts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email      TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ -- soft delete (DEC-076): empty until S7.4.1
);

-- Codes we emailed. Rows are deleted after 24 hours, so the table stays small
-- and needs no extra index.
CREATE TABLE login_codes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email       TEXT NOT NULL,
    code_hash   BYTEA NOT NULL, -- scrambled, never the code itself
    wrong_tries INTEGER NOT NULL DEFAULT 0,
    ip          TEXT NOT NULL,  -- internet address, for the request limit
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at     TIMESTAMPTZ
);

-- One row per login on a device.
CREATE TABLE sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id         UUID NOT NULL REFERENCES accounts (id),
    refresh_token_hash BYTEA NOT NULL UNIQUE, -- scrambled, never the token itself
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_account_id ON sessions (account_id);

-- +goose Down
DROP TABLE sessions;
DROP TABLE login_codes;
DROP TABLE accounts;
