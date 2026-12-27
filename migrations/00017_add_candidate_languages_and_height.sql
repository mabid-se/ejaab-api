-- The languages a candidate speaks, with a level, and their height (M2-03, DEC-093, DEC-094).

-- +goose Up

ALTER TABLE candidates ADD COLUMN height_cm INTEGER CHECK (height_cm BETWEEN 120 AND 230);

-- One row per language of a candidate. The language is an option from the
-- admin's list, so a renamed one changes in every profile.
CREATE TABLE candidate_languages (
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    option_id    UUID NOT NULL REFERENCES options (id),
    level        TEXT NOT NULL CHECK (level IN ('basic', 'conversational', 'fluent', 'native')),
    PRIMARY KEY (candidate_id, option_id) -- the same language can't be saved twice
);
CREATE INDEX candidate_languages_option_id ON candidate_languages (option_id);

-- +goose Down
DROP TABLE candidate_languages;
ALTER TABLE candidates DROP COLUMN height_cm;
