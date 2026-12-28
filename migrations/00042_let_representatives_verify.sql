-- A representative proves their own identity, apart from the candidate's (M3-08, DEC-049,
-- DEC-179).

-- +goose Up

-- Every representative of today starts as never submitted.
ALTER TABLE representatives
    ADD COLUMN verification_status TEXT NOT NULL DEFAULT 'not_submitted' CHECK (verification_status IN (
        'not_submitted', 'pending', 'verified', 'resubmission_required', 'rejected', 'expired'));

-- The files now belong to a candidate or a representative, so candidate_id can be empty
-- and can't be the primary key any more.
ALTER TABLE identity_files
    DROP CONSTRAINT identity_files_pkey,
    ADD COLUMN id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ALTER COLUMN candidate_id DROP NOT NULL,
    -- The account, because a representative can send images before their name.
    ADD COLUMN representative_id UUID UNIQUE REFERENCES accounts (id),
    ADD CONSTRAINT identity_files_one_person CHECK (num_nonnulls(candidate_id, representative_id) = 1),
    -- One row for each person. Normally two empty values count as different, and NULLS NOT
    -- DISTINCT makes them the same.
    ADD CONSTRAINT identity_files_one_row UNIQUE NULLS NOT DISTINCT (candidate_id, representative_id);

ALTER TABLE identity_checks
    ALTER COLUMN candidate_id DROP NOT NULL,
    ALTER COLUMN gender DROP NOT NULL,
    ALTER COLUMN date_of_birth DROP NOT NULL,
    ADD COLUMN representative_id UUID REFERENCES representatives (account_id),
    ADD CONSTRAINT identity_checks_one_person CHECK (num_nonnulls(candidate_id, representative_id) = 1),
    -- We don't ask representatives for these two.
    ADD CONSTRAINT identity_checks_candidate_details CHECK (
        (candidate_id IS NULL) = (gender IS NULL) AND (candidate_id IS NULL) = (date_of_birth IS NULL));
CREATE INDEX identity_checks_representative_id ON identity_checks (representative_id, created_at);
CREATE UNIQUE INDEX identity_checks_one_pending_representative ON identity_checks (representative_id)
    WHERE status = 'pending';

-- +goose Down
-- This stops with an error if a representative has sent something, so it is never deleted
-- by accident.
ALTER TABLE identity_checks
    ALTER COLUMN candidate_id SET NOT NULL,
    ALTER COLUMN gender SET NOT NULL,
    ALTER COLUMN date_of_birth SET NOT NULL,
    DROP CONSTRAINT identity_checks_candidate_details,
    DROP COLUMN representative_id; -- also drops its indexes and its check
ALTER TABLE identity_files
    ALTER COLUMN candidate_id SET NOT NULL,
    DROP COLUMN representative_id,
    DROP COLUMN id,
    ADD CONSTRAINT identity_files_pkey PRIMARY KEY (candidate_id);
ALTER TABLE representatives DROP COLUMN verification_status;
