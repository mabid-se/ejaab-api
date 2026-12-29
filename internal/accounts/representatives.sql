-- name: SaveRepresentativeName :exec
INSERT INTO representatives (account_id, first_name, last_name) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE SET first_name = excluded.first_name, last_name = excluded.last_name;

-- name: GetRepresentative :one
-- The name of a representative and the profile they manage or wait for. LEFT JOIN also
-- returns a representative without a profile, and then its columns are empty.
SELECT representatives.first_name, representatives.last_name, representatives.verification_status,
    candidates.first_name AS candidate_first_name,
    representative_links.relationship, representative_links.role, representative_links.permissions,
    representative_links.status,
    (candidates.account_id IS NOT NULL)::boolean AS joined,
    EXISTS (SELECT 1 FROM consents WHERE candidate_id = candidates.id) AS agreed,
    EXISTS (SELECT 1 FROM identity_files WHERE candidate_id = candidates.id AND selfie_file IS NOT NULL) AS has_selfie
FROM representatives
LEFT JOIN representative_links
    ON representative_links.account_id = representatives.account_id AND representative_links.status IN ('waiting', 'active')
LEFT JOIN candidates ON candidates.id = representative_links.candidate_id
WHERE representatives.account_id = $1;

-- name: CreateDraft :one
INSERT INTO candidates (first_name, last_name, gender, date_of_birth, country) VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: LinkRepresentative :exec
INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
VALUES ($1, $2, $3, $4, $5);

-- name: LockManagedCandidate :one
-- The profile that a representative manages. FOR UPDATE makes other changes to the
-- same profile wait, so the candidate can't join in the middle of a correction.
SELECT candidates.id, candidates.account_id, candidates.gender, candidates.date_of_birth
FROM representative_links JOIN candidates ON candidates.id = representative_links.candidate_id
WHERE representative_links.account_id = $1 AND representative_links.status = 'active' AND candidates.deleted_at IS NULL
FOR UPDATE OF candidates;

-- name: CorrectDraft :exec
-- A corrected gender empties hijab and beard, as in SaveCandidate.
UPDATE candidates
SET gender = $2, date_of_birth = $3,
    hijab = CASE WHEN gender = $2 THEN hijab END, beard = CASE WHEN gender = $2 THEN beard END
WHERE id = $1;

-- name: CorrectRelationship :exec
UPDATE representative_links SET relationship = $2 WHERE account_id = $1 AND status = 'active';

-- name: HideDraft :exec
UPDATE candidates SET deleted_at = now() WHERE id = $1;

-- name: EndLinks :exec
UPDATE representative_links SET status = 'ended', ended_at = now() WHERE candidate_id = $1 AND status = 'active';
