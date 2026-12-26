-- Apple sign-in (M1-08).

-- +goose Up

-- Apple's fixed ID for the person, which stays the same when their email changes
-- or is hidden. Empty for people who never used Apple.
ALTER TABLE accounts ADD COLUMN apple_id TEXT UNIQUE;

-- +goose Down
ALTER TABLE accounts DROP COLUMN apple_id;
