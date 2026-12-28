-- name: HasPendingCheck :one
SELECT EXISTS (
    SELECT 1 FROM identity_checks
    WHERE (candidate_id = @candidate_id OR representative_id = @representative_id) AND status = 'pending');

-- name: GetNewestCheck :one
-- What was decided about the identity that was sent last.
SELECT status, reject_reason FROM identity_checks
WHERE candidate_id = @candidate_id OR representative_id = @representative_id
ORDER BY created_at DESC LIMIT 1;

-- name: GetNewestProfileReview :one
-- What was decided about the profile that was sent last. The reasons are empty and the
-- note is null unless it was rejected.
SELECT reject_reasons, note FROM profile_reviews
WHERE candidate_id = $1 AND kind = 'profile' ORDER BY created_at DESC LIMIT 1;

-- name: IsDiscoverable :one
SELECT EXISTS (SELECT 1 FROM discoverable_candidates WHERE id = $1);

-- name: AddIdentityCheck :exec
-- Copies the profile and the ID of this moment, for the officer.
INSERT INTO identity_checks (candidate_id, first_name, last_name, gender, date_of_birth, document_type,
    document_country, front_file, back_file, selfie_file)
SELECT candidates.id, candidates.first_name, candidates.last_name, candidates.gender, candidates.date_of_birth,
    files.document_type, files.document_country, files.front_file, files.back_file, files.selfie_file
FROM candidates JOIN identity_files AS files ON files.candidate_id = candidates.id
WHERE candidates.id = $1;

-- name: AddRepresentativeCheck :exec
-- The same for a representative, who has no gender or date of birth.
INSERT INTO identity_checks (representative_id, first_name, last_name, document_type, document_country,
    front_file, back_file, selfie_file)
SELECT representatives.account_id, representatives.first_name, representatives.last_name,
    files.document_type, files.document_country, files.front_file, files.back_file, files.selfie_file
FROM representatives JOIN identity_files AS files ON files.representative_id = representatives.account_id
WHERE representatives.account_id = $1;

-- name: SetRepresentativeStatus :exec
UPDATE representatives SET verification_status = $2 WHERE account_id = $1;

-- name: AddProfileReview :exec
INSERT INTO profile_reviews (candidate_id, kind) VALUES ($1, 'profile');

-- name: SetVerificationPending :exec
UPDATE candidates SET verification_status = 'pending' WHERE id = $1;

-- name: SetApprovalPending :exec
UPDATE candidates SET approval_status = 'pending' WHERE id = $1;

-- name: IsFileInACheck :one
-- Whether an officer still needs this file, or it proves who the person is now: it is
-- in the open check or in the newest approved one.
SELECT EXISTS (
    SELECT 1 FROM identity_checks AS checks
    WHERE (checks.candidate_id = @candidate_id OR checks.representative_id = @representative_id)
        AND @file::uuid IN (front_file, back_file, selfie_file)
        AND (status = 'pending' OR status = 'approved' AND NOT EXISTS (
            SELECT 1 FROM identity_checks AS newer
            WHERE (newer.candidate_id = @candidate_id OR newer.representative_id = @representative_id)
                AND newer.status = 'approved'
                AND newer.created_at > checks.created_at)));
