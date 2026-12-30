-- Who must not find whom (M4-02, DEC-015, DEC-016, DEC-057, DEC-059).

-- +goose Up

-- What one candidate did about another. A row is never deleted: undoing it fills undone_at,
-- so the history stays complete (DEC-017).
CREATE TABLE relationship_events (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id       UUID NOT NULL REFERENCES candidates (id), -- who did it
    other_candidate_id UUID NOT NULL REFERENCES candidates (id), -- to whom
    kind               TEXT NOT NULL CHECK (kind IN (
        'blocked', 'hidden_from', 'rejected', 'connection_ended', 'not_interested')),
    account_id         UUID NOT NULL REFERENCES accounts (id), -- the candidate's own, or a representative's
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at          TIMESTAMPTZ, -- empty while it counts
    CONSTRAINT relationship_events_two_people CHECK (candidate_id <> other_candidate_id)
);
-- The same thing can count only once at a time. After it is undone, it can happen again.
CREATE UNIQUE INDEX relationship_events_one_that_counts
    ON relationship_events (candidate_id, other_candidate_id, kind) WHERE undone_at IS NULL;
CREATE INDEX relationship_events_candidate ON relationship_events (candidate_id);
CREATE INDEX relationship_events_other_candidate ON relationship_events (other_candidate_id);
CREATE INDEX relationship_events_account ON relationship_events (account_id);

-- What the candidate chose. It is apart from what the moderators decided.
ALTER TABLE candidates ADD COLUMN profile_visibility TEXT NOT NULL DEFAULT 'discoverable'
    CHECK (profile_visibility IN ('discoverable', 'hidden', 'found_match'));

-- As in M3-05, but a profile that its candidate hid is not found either.
CREATE OR REPLACE VIEW discoverable_candidates AS
SELECT candidates.id
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE candidates.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND candidates.verification_status = 'verified' AND candidates.approval_status = 'approved'
    AND candidates.profile_visibility = 'discoverable';

-- Who can't find whom: viewer_id can't find candidate_id, because of this kind of event.
-- Search, profiles, recommendations and shortlists all read this, so the rule is in one place.
CREATE VIEW exclusions AS
-- Everything except "Not interested" hides the person who did it from the other one.
SELECT other_candidate_id AS viewer_id, candidate_id, kind
FROM relationship_events WHERE undone_at IS NULL AND kind <> 'not_interested'
UNION ALL
-- These two hide the other one from the person who did it.
SELECT candidate_id AS viewer_id, other_candidate_id AS candidate_id, kind
FROM relationship_events WHERE undone_at IS NULL AND kind IN ('blocked', 'not_interested');

-- +goose Down
-- This deletes who blocked, rejected or hid whom, and shows hidden profiles again. Only use
-- it on a test database.
DROP VIEW exclusions;
CREATE OR REPLACE VIEW discoverable_candidates AS
SELECT candidates.id
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE candidates.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND candidates.verification_status = 'verified' AND candidates.approval_status = 'approved';
ALTER TABLE candidates DROP COLUMN profile_visibility;
DROP TABLE relationship_events;
