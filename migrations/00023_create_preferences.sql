-- What a candidate looks for in a partner (M2-09, DEC-006, FR-MAT-001 to 003).

-- +goose Up

-- One row per candidate and field. A field without a row is "No Preference".
-- Preferences are private: other users never see them.
CREATE TABLE preferences (
    candidate_id    UUID NOT NULL REFERENCES candidates (id),
    field           TEXT NOT NULL CHECK (field IN (
        'maritalStatus', 'sect', 'movement', 'madhhab', 'practice', 'prayer', 'hijab', 'beard', 'halalDiet', 'revert',
        'smoking', 'nationality', 'country', 'city', 'educationLevel', 'fieldOfStudy', 'profession', 'language', 'age',
        'heightCm', 'livingArrangement', 'relocation', 'futureChildren', 'partnerCareer', 'existingChildren',
        'familyRole', 'marriageTimeline')),
    level           TEXT NOT NULL CHECK (level IN ('mandatory', 'preferred')),
    -- Answers, country codes or option IDs. Empty for a range, and for a field
    -- where both people's own answers are compared.
    accepted_values TEXT[] CHECK (cardinality(accepted_values) BETWEEN 1 AND 50),
    minimum         INTEGER,
    maximum         INTEGER,
    PRIMARY KEY (candidate_id, field),
    CHECK (minimum <= maximum), -- also true when one of them is empty
    CONSTRAINT preferences_only_preferred CHECK (
        level = 'preferred' OR field NOT IN ('marriageTimeline', 'familyRole', 'movement', 'madhhab'))
);

-- +goose Down
DROP TABLE preferences;
