-- name: ListProfileReviews :many
-- Whoever waits longest is first. A profile only appears once the identity is verified, so
-- nobody reviews the profile of an unproven person. An edit of a live profile doesn't wait
-- for that, because the identity was verified before. The same rules are in the count.
SELECT reviews.id, reviews.kind, candidates.first_name, candidates.last_name, reviews.created_at
FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.status = 'pending' AND (reviews.kind <> 'profile' OR candidates.verification_status = 'verified')
ORDER BY reviews.created_at, reviews.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountProfileReviews :one
-- Together the two numbers are the whole queue. The home page shows them apart.
SELECT count(*) FILTER (WHERE reviews.kind = 'profile') AS profiles,
    count(*) FILTER (WHERE reviews.kind <> 'profile') AS edits
FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.status = 'pending' AND (reviews.kind <> 'profile' OR candidates.verification_status = 'verified');

-- name: GetProfileReview :one
-- A review that is in the queue, with the owner's account and the selfie that an officer
-- approved last.
SELECT reviews.kind, reviews.photo_id, reviews.candidate_id, candidates.account_id, checks.selfie_file
FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN identity_checks AS checks ON checks.candidate_id = candidates.id AND checks.status = 'approved'
WHERE reviews.id = $1 AND reviews.status = 'pending' AND (reviews.kind <> 'profile' OR candidates.verification_status = 'verified')
ORDER BY checks.created_at DESC LIMIT 1;

-- name: LockReviewedCandidate :one
-- FOR UPDATE makes another decision wait, and also a change by the candidate, such as
-- removing the photo. Everyone locks the candidate first, so nobody waits forever.
SELECT candidates.id FROM profile_reviews AS reviews
JOIN candidates ON candidates.id = reviews.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE reviews.id = $1
FOR UPDATE OF candidates;

-- name: GetReviewStatus :one
-- Read this after LockReviewedCandidate, to see what happened while it waited.
SELECT status FROM profile_reviews WHERE id = $1;

-- name: DecideProfileReview :exec
UPDATE profile_reviews
SET status = $2, decided_by = $3, reject_reasons = $4, note = $5, decided_at = now()
WHERE id = $1;

-- name: SetApprovalStatus :exec
UPDATE candidates SET approval_status = $2 WHERE id = $1;

-- name: MakeMainPhoto :exec
-- Puts this photo before all the others.
UPDATE photos SET position = (
    SELECT min(others.position) - 1 FROM photos AS others
    WHERE others.candidate_id = photos.candidate_id AND others.removed_at IS NULL)
WHERE photos.id = $1;
