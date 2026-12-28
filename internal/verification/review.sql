-- name: HasPendingCheck :one
SELECT EXISTS (SELECT 1 FROM identity_checks WHERE candidate_id = $1 AND status = 'pending');

-- name: AddIdentityCheck :exec
-- Copies the profile and the ID of this moment, for the officer.
INSERT INTO identity_checks (candidate_id, first_name, last_name, gender, date_of_birth, document_type,
    document_country, front_file, back_file, selfie_file)
SELECT candidates.id, candidates.first_name, candidates.last_name, candidates.gender, candidates.date_of_birth,
    files.document_type, files.document_country, files.front_file, files.back_file, files.selfie_file
FROM candidates JOIN identity_files AS files ON files.candidate_id = candidates.id
WHERE candidates.id = $1;

-- name: AddProfileReview :exec
INSERT INTO profile_reviews (candidate_id, kind) VALUES ($1, 'profile');

-- name: SetReviewStatuses :exec
UPDATE candidates SET verification_status = $2, approval_status = $3 WHERE id = $1;

-- name: IsFileInACheck :one
-- Whether an officer still needs this file, or it proves who the candidate is now: it is
-- in the open check or in the newest approved one.
SELECT EXISTS (
    SELECT 1 FROM identity_checks AS checks
    WHERE checks.candidate_id = @candidate_id AND @file::uuid IN (front_file, back_file, selfie_file)
        AND (status = 'pending' OR status = 'approved' AND NOT EXISTS (
            SELECT 1 FROM identity_checks AS newer
            WHERE newer.candidate_id = checks.candidate_id AND newer.status = 'approved'
                AND newer.created_at > checks.created_at)));
