-- A candidate's name, nationalities, origin and residence (M2-01, DEC-004).

-- +goose Up

-- All of them are empty until the candidate saves this section. first_name also
-- says whether that has happened, because it can't be empty afterwards.
ALTER TABLE candidates
    ADD COLUMN first_name    TEXT CHECK (first_name <> ''),
    ADD COLUMN last_name     TEXT CHECK (last_name <> ''), -- empty when the person has only one name
    -- A list of country codes. The first one is the primary nationality.
    ADD COLUMN nationalities TEXT[] NOT NULL DEFAULT '{}' CHECK (cardinality(nationalities) <= 5),
    ADD COLUMN origin        TEXT CHECK (origin ~ '^[A-Z]{2}$'),
    -- Where the person lives. accounts.country stays the answer from sign-up.
    ADD COLUMN country       TEXT CHECK (country ~ '^[A-Z]{2}$'),
    ADD COLUMN city_id       UUID REFERENCES options (id);
CREATE INDEX candidates_city_id ON candidates (city_id);

-- +goose Down
ALTER TABLE candidates
    DROP COLUMN first_name,
    DROP COLUMN last_name,
    DROP COLUMN nationalities,
    DROP COLUMN origin,
    DROP COLUMN country,
    DROP COLUMN city_id; -- this also drops its index
