-- A candidate's education, field of study, profession and job title (M2-02, DEC-092).

-- +goose Up

-- All of them can stay empty. Three are options from the admin's lists, so a
-- renamed option changes in every profile.
ALTER TABLE candidates
    ADD COLUMN education_level_id UUID REFERENCES options (id),
    ADD COLUMN field_of_study_id  UUID REFERENCES options (id),
    ADD COLUMN profession_id      UUID REFERENCES options (id),
    ADD COLUMN job_title          TEXT CHECK (job_title <> ''); -- only shown, never used for matching
CREATE INDEX candidates_education_level_id ON candidates (education_level_id);
CREATE INDEX candidates_field_of_study_id ON candidates (field_of_study_id);
CREATE INDEX candidates_profession_id ON candidates (profession_id);

-- +goose Down
ALTER TABLE candidates
    DROP COLUMN education_level_id, -- dropping a column also drops its index
    DROP COLUMN field_of_study_id,
    DROP COLUMN profession_id,
    DROP COLUMN job_title;
