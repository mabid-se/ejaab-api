-- A verified person changed their name, gender or date of birth, and an officer has not
-- approved it yet. Until then the old details stay live (M3-10, DEC-098, DEC-123).

-- +goose Up

-- At most one row for each person, with all their new details. The ones that don't change
-- are copied from the live ones. The row is deleted when the change is approved or
-- cancelled, or rejected for good.
CREATE TABLE identity_changes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id      UUID UNIQUE REFERENCES candidates (id),
    representative_id UUID UNIQUE REFERENCES representatives (account_id),
    first_name        TEXT NOT NULL,
    last_name         TEXT,
    gender            TEXT CHECK (gender IN ('male', 'female')),
    date_of_birth     DATE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT identity_changes_one_person CHECK (num_nonnulls(candidate_id, representative_id) = 1),
    -- We don't ask representatives for these two.
    CONSTRAINT identity_changes_candidate_details CHECK (
        (candidate_id IS NULL) = (gender IS NULL) AND (candidate_id IS NULL) = (date_of_birth IS NULL))
);

-- +goose Down
-- This deletes the changes that wait. Only use it on a test database.
DROP TABLE identity_changes;
