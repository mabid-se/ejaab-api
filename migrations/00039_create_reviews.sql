-- A finished profile is sent for review: an officer checks the identity, and a moderator
-- the profile (M3-01, DEC-011).

-- +goose Up

-- Every profile of today starts as never submitted.
ALTER TABLE candidates
    ADD COLUMN verification_status TEXT NOT NULL DEFAULT 'not_submitted' CHECK (verification_status IN (
        'not_submitted', 'pending', 'verified', 'resubmission_required', 'rejected', 'expired')),
    ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'draft'
        CHECK (approval_status IN ('draft', 'pending', 'approved', 'rejected'));

-- One row each time an identity is sent. It is a copy, so an officer always sees what was
-- sent, also when the profile changes later.
CREATE TABLE identity_checks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id     UUID NOT NULL REFERENCES candidates (id),
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    first_name       TEXT NOT NULL,
    last_name        TEXT,
    gender           TEXT NOT NULL CHECK (gender IN ('male', 'female')),
    date_of_birth    DATE NOT NULL,
    document_type    TEXT NOT NULL CHECK (document_type IN ('passport', 'national_id', 'driving_licence')),
    document_country TEXT NOT NULL,
    -- The names of the files in R2, as in identity_files.
    front_file       UUID NOT NULL,
    back_file        UUID,
    selfie_file      UUID NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(), -- when it was sent
    CONSTRAINT identity_checks_only_a_passport_has_no_back CHECK ((document_type = 'passport') = (back_file IS NULL))
);
CREATE INDEX identity_checks_candidate_id ON identity_checks (candidate_id, created_at);
-- Never two open checks for one person.
CREATE UNIQUE INDEX identity_checks_one_pending ON identity_checks (candidate_id) WHERE status = 'pending';

-- One row for each thing that a moderator must look at. M3-07 and M3-10 add more kinds.
CREATE TABLE profile_reviews (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    kind         TEXT NOT NULL CHECK (kind IN ('profile')),
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now() -- when it was sent
);
CREATE INDEX profile_reviews_candidate_id ON profile_reviews (candidate_id, created_at);
CREATE UNIQUE INDEX profile_reviews_one_pending_profile ON profile_reviews (candidate_id)
    WHERE status = 'pending' AND kind = 'profile';

ALTER TABLE profile_history
    DROP CONSTRAINT profile_history_action_check,
    ADD CONSTRAINT profile_history_action_check CHECK (action IN (
        'profile_changed', 'preferences_changed', 'photo_added', 'photo_removed', 'photos_reordered',
        'id_document_changed', 'representative_invited', 'representative_added', 'representative_removed',
        'role_changed', 'profile_submitted'));

-- +goose Down
-- This stops with an error if something was submitted, so the history is never deleted by
-- accident.
ALTER TABLE profile_history
    DROP CONSTRAINT profile_history_action_check,
    ADD CONSTRAINT profile_history_action_check CHECK (action IN (
        'profile_changed', 'preferences_changed', 'photo_added', 'photo_removed', 'photos_reordered',
        'id_document_changed', 'representative_invited', 'representative_added', 'representative_removed',
        'role_changed'));
DROP TABLE profile_reviews;
DROP TABLE identity_checks;
ALTER TABLE candidates
    DROP COLUMN approval_status,
    DROP COLUMN verification_status;
