-- The country the user lives in (M1-12). Representatives have one too, so it is
-- on the account and not on the candidate.

-- +goose Up

-- An ISO 3166-1 code such as PK. Empty until the user answers during sign-up.
ALTER TABLE accounts ADD COLUMN country TEXT CHECK (country ~ '^[A-Z]{2}$');

-- +goose Down
ALTER TABLE accounts DROP COLUMN country;
