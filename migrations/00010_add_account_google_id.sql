-- Google sign-in (M1-07).

-- +goose Up

-- Google's fixed number for the person, which stays the same when their email
-- changes. Empty for people who never used Google.
ALTER TABLE accounts ADD COLUMN google_id TEXT UNIQUE;

-- +goose Down
ALTER TABLE accounts DROP COLUMN google_id;
