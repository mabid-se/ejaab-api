-- Who sees the photos of a candidate (M2-14, DEC-013, DEC-086). Levels, from most to
-- least open: verified_users, accepted_connections, only_me.

-- +goose Up

-- Every candidate, also those who already exist, starts with the default of DEC-086.
ALTER TABLE candidates
    ADD COLUMN album_visibility TEXT NOT NULL DEFAULT 'verified_users'
        CHECK (album_visibility IN ('verified_users', 'accepted_connections', 'only_me')),
    ADD COLUMN blur_until_accepted BOOLEAN NOT NULL DEFAULT false;

-- The level that the candidate chose for one photo. NULL follows the album. The
-- album can be stricter than this, and then the album counts.
ALTER TABLE photos
    ADD COLUMN visibility TEXT
        CHECK (visibility IN ('verified_users', 'accepted_connections', 'only_me'));

-- +goose Down
ALTER TABLE photos DROP COLUMN visibility;
ALTER TABLE candidates DROP COLUMN album_visibility, DROP COLUMN blur_until_accepted;
