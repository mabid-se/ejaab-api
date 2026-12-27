-- Who sees each answer of a candidate, the surname and the phone number (M2-15,
-- DEC-088, DEC-089, DEC-175).

-- +goose Up

-- One row for each field that the candidate chose a level for. A field without a
-- row has its default, which is in the code. Levels, from most to least open:
-- verified_users, accepted_connections, only_me.
CREATE TABLE field_visibility (
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    field        TEXT NOT NULL CHECK (field IN (
        'residence', 'existingChildren', 'nationalities', 'origin', 'education', 'profession', 'languages', 'height',
        'aboutMe', 'aboutMyFamily', 'lookingFor', 'practice', 'prayer', 'hijab', 'beard', 'halalDiet', 'sect',
        'movement', 'madhhab', 'maritalStatus', 'futureChildren', 'familyRole', 'livingArrangement', 'relocation',
        'careerPlan', 'partnerCareer', 'marriageTimeline', 'revert', 'smoking')),
    level        TEXT NOT NULL CHECK (level IN ('verified_users', 'accepted_connections', 'only_me')),
    PRIMARY KEY (candidate_id, field)
);

-- The full name is shown at first (DEC-089).
-- phone_visibility has no default, because the candidate must choose (DEC-175). So a
-- number without a choice can't be saved, and no choice stays behind without a number.
ALTER TABLE candidates
    ADD COLUMN first_name_only BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN phone_number TEXT CHECK (phone_number ~ '^\+[1-9][0-9]{7,14}$'),
    ADD COLUMN phone_visibility TEXT CHECK (phone_visibility IN ('private', 'open')),
    ADD CONSTRAINT candidates_phone_needs_a_choice CHECK ((phone_number IS NULL) = (phone_visibility IS NULL));

-- +goose Down
ALTER TABLE candidates
    DROP CONSTRAINT candidates_phone_needs_a_choice,
    DROP COLUMN first_name_only, DROP COLUMN phone_number, DROP COLUMN phone_visibility;
DROP TABLE field_visibility;
