-- Connected people can still open a profile that its candidate hid (M5-09, DEC-061). This
-- changes only views, so no data can be lost.

-- +goose Up

-- What the moderators decided: verified, approved and not deleted. It says nothing about
-- what the candidate chose.
CREATE VIEW live_candidates AS
SELECT candidates.id
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE candidates.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND candidates.verification_status = 'verified' AND candidates.approval_status = 'approved';

-- Who can be found by new people. The same as in M4-02.
CREATE OR REPLACE VIEW discoverable_candidates AS
SELECT candidates.id
FROM live_candidates JOIN candidates ON candidates.id = live_candidates.id
WHERE candidates.profile_visibility = 'discoverable';

-- As in M4-04, but whoever is connected with the candidate can also open a profile that is
-- hidden or found a match.
CREATE OR REPLACE VIEW viewable_candidates AS
SELECT viewers.id AS viewer_id, candidates.id AS candidate_id
FROM live_candidates
JOIN candidates ON candidates.id = live_candidates.id
JOIN candidates AS viewers ON viewers.gender <> candidates.gender
WHERE (candidates.profile_visibility = 'discoverable' OR EXISTS (
        SELECT 1 FROM connected_candidates AS connected
        WHERE connected.candidate_id = viewers.id AND connected.other_candidate_id = candidates.id))
    AND NOT EXISTS (
        SELECT 1 FROM exclusions
        WHERE exclusions.viewer_id = viewers.id AND exclusions.candidate_id = candidates.id
            AND exclusions.kind <> 'not_interested');

-- +goose Down
CREATE OR REPLACE VIEW viewable_candidates AS
SELECT viewers.id AS viewer_id, candidates.id AS candidate_id
FROM discoverable_candidates
JOIN candidates ON candidates.id = discoverable_candidates.id
JOIN candidates AS viewers ON viewers.gender <> candidates.gender
WHERE NOT EXISTS (
    SELECT 1 FROM exclusions
    WHERE exclusions.viewer_id = viewers.id AND exclusions.candidate_id = candidates.id
        AND exclusions.kind <> 'not_interested');
CREATE OR REPLACE VIEW discoverable_candidates AS
SELECT candidates.id
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE candidates.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND candidates.verification_status = 'verified' AND candidates.approval_status = 'approved'
    AND candidates.profile_visibility = 'discoverable';
DROP VIEW live_candidates;
