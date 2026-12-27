-- The three texts that a candidate writes about themselves (M2-04, DEC-095).

-- +goose Up

-- All of them can stay empty. Postgres counts characters here, not bytes, so an
-- Urdu letter counts as one.
ALTER TABLE candidates
    ADD COLUMN about_me        TEXT CHECK (char_length(about_me) BETWEEN 1 AND 1000),
    ADD COLUMN about_my_family TEXT CHECK (char_length(about_my_family) BETWEEN 1 AND 1000),
    ADD COLUMN looking_for     TEXT CHECK (char_length(looking_for) BETWEEN 1 AND 1000);

-- +goose Down
ALTER TABLE candidates
    DROP COLUMN about_me,
    DROP COLUMN about_my_family,
    DROP COLUMN looking_for;
