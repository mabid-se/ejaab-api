-- name: ListIdentityChecks :many
-- Whoever waits longest is first. Deleted profiles are left out, as in the count.
SELECT checks.id, checks.first_name, checks.last_name, checks.created_at
FROM identity_checks AS checks
JOIN candidates ON candidates.id = checks.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE checks.status = 'pending'
ORDER BY checks.created_at, checks.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountIdentityChecks :one
SELECT count(*) FROM identity_checks AS checks
JOIN candidates ON candidates.id = checks.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE checks.status = 'pending';

-- name: GetIdentityCheck :one
-- With the main photo, which is empty if the candidate has removed every photo.
SELECT sqlc.embed(checks), photos.id AS main_photo
FROM identity_checks AS checks
JOIN candidates ON candidates.id = checks.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
LEFT JOIN photos ON photos.candidate_id = checks.candidate_id AND photos.removed_at IS NULL
WHERE checks.id = $1
ORDER BY photos.position LIMIT 1;

-- name: LockIdentityCheck :one
-- FOR UPDATE makes a second decision wait, and then see the first one. The candidate is
-- locked too, so the profile can't change in the middle.
SELECT checks.* FROM identity_checks AS checks
JOIN candidates ON candidates.id = checks.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE checks.id = $1
FOR UPDATE OF checks, candidates;

-- name: LockFingerprint :exec
-- Lets one approval of the same document happen at a time, so two candidates can't both
-- get it. The lock ends with the transaction.
SELECT pg_advisory_xact_lock(hashtext(encode(@number_fingerprint::bytea, 'hex')));

-- name: IsDocumentUsed :one
-- Whether another candidate, who is not deleted, was approved with this document.
SELECT EXISTS (
    SELECT 1 FROM identity_checks AS checks
    JOIN candidates ON candidates.id = checks.candidate_id AND candidates.deleted_at IS NULL
    JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
    WHERE checks.number_fingerprint = @number_fingerprint AND checks.candidate_id <> @candidate_id);

-- name: DecideIdentityCheck :exec
UPDATE identity_checks
SET status = $2, reject_reason = $3, decided_by = $4, expires_on = $5, number_fingerprint = $6, decided_at = now()
WHERE id = $1;

-- name: SetVerificationStatus :one
-- Returns the account to notify.
UPDATE candidates SET verification_status = $2 WHERE id = $1 RETURNING account_id;
