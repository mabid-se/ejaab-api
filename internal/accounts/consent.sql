-- name: CountNewLinks :one
-- Counts the links of the representative, not of one draft. Otherwise someone could
-- cancel the draft and start again to get more links.
SELECT count(*)
FROM links JOIN representative_links ON representative_links.candidate_id = links.candidate_id
WHERE representative_links.account_id = $1 AND links.kind = 'consent'
    AND links.created_at > clock_timestamp() - interval '24 hours';

-- name: CreateLink :one
INSERT INTO links (kind, candidate_id, token_hash, expires_at)
VALUES ('consent', $1, $2, clock_timestamp() + interval '14 days')
RETURNING id, created_at, expires_at;

-- name: CloseOlderLinks :exec
UPDATE links SET used_at = now() WHERE candidate_id = $1 AND created_at < $2 AND used_at IS NULL;

-- name: DeleteLink :exec
DELETE FROM links WHERE id = $1;

-- name: LockOpenLink :one
-- A link that still works, and who it is about. FOR UPDATE makes two answers to the
-- same link wait for each other, and also a representative who changes the draft.
SELECT links.id, links.kind, links.candidate_id, candidates.first_name AS candidate_first_name, candidates.country,
    representatives.account_id AS representative_id, representatives.first_name, representatives.last_name,
    representative_links.relationship
FROM links
JOIN candidates ON candidates.id = links.candidate_id
JOIN representative_links
    ON representative_links.candidate_id = candidates.id AND representative_links.status = 'active'
JOIN representatives ON representatives.account_id = representative_links.account_id
WHERE links.token_hash = $1 AND links.used_at IS NULL AND links.expires_at > now()
    AND candidates.account_id IS NULL AND candidates.deleted_at IS NULL
FOR UPDATE OF candidates, links;

-- name: UseLink :exec
UPDATE links SET used_at = now() WHERE id = $1;

-- name: JoinCandidate :exec
UPDATE candidates SET account_id = $2 WHERE id = $1;

-- name: BecomeCandidate :exec
-- A country that the user chose at sign-up stays.
UPDATE accounts SET type = 'candidate', country = coalesce(country, sqlc.narg(country)) WHERE id = $1;

-- name: SaveConsent :exec
INSERT INTO consents (candidate_id, account_id, representative_id, relationship, consent_text)
VALUES ($1, $2, $3, $4, $5);
