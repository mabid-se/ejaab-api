-- What a moderator decided about a profile, and which profiles others can find (M3-05,
-- DEC-011).

-- +goose Up
ALTER TABLE profile_reviews
    ADD COLUMN reject_reasons TEXT[] NOT NULL DEFAULT '{}' CHECK (reject_reasons <@ ARRAY[
        'photo_not_you', 'photo_face_unclear', 'photo_not_allowed', 'text_contact_details',
        'text_caste_or_complexion', 'text_not_allowed', 'other']), -- <@ means: all of them are in this list
    ADD COLUMN note TEXT CHECK (length(note) BETWEEN 1 AND 500), -- the user sees it
    ADD COLUMN decided_by UUID REFERENCES admin_users (id),
    ADD COLUMN decided_at TIMESTAMPTZ,
    ADD CONSTRAINT profile_reviews_decision_is_complete CHECK (
        (status = 'pending') = (decided_at IS NULL)
        AND (status = 'pending') = (decided_by IS NULL)
        AND (status = 'rejected') = (cardinality(reject_reasons) > 0)
        AND (status = 'rejected' OR note IS NULL)
        AND ('other' <> ALL (reject_reasons) OR note IS NOT NULL));
CREATE INDEX profile_reviews_decided_by ON profile_reviews (decided_by);

-- The candidates that others can find. A view is a saved query that can be read like a
-- table, so this rule is in one place.
CREATE VIEW discoverable_candidates AS
SELECT candidates.id
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE candidates.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND candidates.verification_status = 'verified' AND candidates.approval_status = 'approved';

-- +goose Down
-- This deletes what the moderators decided. Only use it on a test database.
DROP VIEW discoverable_candidates;
ALTER TABLE profile_reviews
    DROP CONSTRAINT profile_reviews_decision_is_complete,
    DROP COLUMN decided_at,
    DROP COLUMN decided_by,
    DROP COLUMN note,
    DROP COLUMN reject_reasons;
