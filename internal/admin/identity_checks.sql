-- name: ListIdentityChecks :many
-- Whoever waits longest is first. Deleted people are left out, as in the count. A check
-- belongs to a candidate or a representative, and coalesce takes the ID that is there.
SELECT checks.id, (checks.representative_id IS NOT NULL)::boolean AS is_representative,
    checks.first_name, checks.last_name, checks.created_at
FROM identity_checks AS checks
LEFT JOIN candidates ON candidates.id = checks.candidate_id
JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
WHERE checks.status = 'pending' AND candidates.deleted_at IS NULL
ORDER BY checks.created_at, checks.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountIdentityChecks :one
SELECT count(*) FROM identity_checks AS checks
LEFT JOIN candidates ON candidates.id = checks.candidate_id
JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
WHERE checks.status = 'pending' AND candidates.deleted_at IS NULL;

-- name: GetIdentityCheck :one
-- With the main photo, which is empty for a representative, or if the candidate has removed
-- every photo.
SELECT sqlc.embed(checks), photos.id AS main_photo
FROM identity_checks AS checks
LEFT JOIN candidates ON candidates.id = checks.candidate_id
JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
LEFT JOIN photos ON photos.candidate_id = checks.candidate_id AND photos.removed_at IS NULL
WHERE checks.id = $1 AND candidates.deleted_at IS NULL
ORDER BY photos.position LIMIT 1;

-- name: LockIdentityCheck :one
-- FOR UPDATE makes a second decision wait, and then see the first one. The account is
-- locked as in LockAccount, so a representative can't change anything in the middle.
SELECT checks.* FROM identity_checks AS checks
LEFT JOIN candidates ON candidates.id = checks.candidate_id
JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
WHERE checks.id = $1 AND candidates.deleted_at IS NULL
FOR UPDATE OF checks FOR NO KEY UPDATE OF accounts;

-- name: LockFingerprint :exec
-- Lets one approval of the same document happen at a time, so two people can't both
-- get it. The lock ends with the transaction.
SELECT pg_advisory_xact_lock(hashtext(encode(@number_fingerprint::bytea, 'hex')));

-- name: IsDocumentUsed :one
-- Whether another candidate, who is not deleted, was approved with this document. For a
-- representative, whether another representative was. One person may be both, in two
-- accounts. The ID of the other kind is empty, and that comparison never matches.
SELECT EXISTS (
    SELECT 1 FROM identity_checks AS checks
    LEFT JOIN candidates ON candidates.id = checks.candidate_id
    JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
    WHERE checks.number_fingerprint = @number_fingerprint AND candidates.deleted_at IS NULL
        AND (checks.candidate_id <> @candidate_id OR checks.representative_id <> @representative_id));

-- name: DecideIdentityCheck :exec
UPDATE identity_checks
SET status = $2, reject_reason = $3, decided_by = $4, expires_on = $5, number_fingerprint = $6, decided_at = now()
WHERE id = $1;

-- name: SetVerificationStatus :one
-- Returns the account to notify.
UPDATE candidates SET verification_status = $2 WHERE id = $1 RETURNING account_id;
