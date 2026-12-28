-- name: ListProfileReviews :many
-- Whoever waits longest is first. A profile only appears once the identity is verified, so
-- nobody reviews the profile of an unproven person. The same rules are in the count.
SELECT reviews.id, reviews.kind, candidates.first_name, candidates.last_name, reviews.created_at
FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.status = 'pending' AND candidates.verification_status = 'verified'
ORDER BY reviews.created_at, reviews.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountProfileReviews :one
SELECT count(*) FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.status = 'pending' AND candidates.verification_status = 'verified';

-- name: GetProfileReview :one
-- A review that is in the queue, with the owner's account and the selfie that an officer
-- approved last.
SELECT reviews.kind, reviews.candidate_id, candidates.account_id, checks.selfie_file
FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN identity_checks AS checks ON checks.candidate_id = candidates.id AND checks.status = 'approved'
WHERE reviews.id = $1 AND reviews.status = 'pending' AND candidates.verification_status = 'verified'
ORDER BY checks.created_at DESC LIMIT 1;

-- name: LockProfileReview :one
-- FOR UPDATE makes a second decision wait, and then see the first one. The candidate is
-- locked too, so the profile can't change in the middle.
SELECT reviews.status FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.id = $1
FOR UPDATE OF reviews, candidates;

-- name: DecideProfileReview :exec
UPDATE profile_reviews
SET status = $2, decided_by = $3, reject_reasons = $4, note = $5, decided_at = now()
WHERE id = $1;

-- name: SetApprovalStatus :exec
UPDATE candidates SET approval_status = $2 WHERE id = $1;
