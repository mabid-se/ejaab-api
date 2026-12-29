-- name: GetCurrentDocument :one
-- The ID document that was approved last. A new one can be sent from the reminder on.
SELECT front_file, expires_on, (expiry_reminded_at IS NOT NULL OR has_expired)::boolean AS can_renew
FROM current_documents WHERE candidate_id = @candidate_id OR representative_id = @representative_id;

-- name: LockExpiredCandidates :many
-- Finds who must become expired, and waits for whoever is changing them now. Meanwhile a
-- new document can be sent or approved, so ExpireCandidates looks again.
SELECT id FROM candidates WHERE id IN (
    SELECT candidate_id FROM current_documents
    WHERE has_expired AND verification_status = 'verified' AND NOT new_one_waits)
FOR UPDATE;

-- name: ExpireCandidates :execrows
UPDATE candidates SET verification_status = 'expired' WHERE id = ANY(@ids::uuid[]) AND id IN (
    SELECT candidate_id FROM current_documents
    WHERE has_expired AND verification_status = 'verified' AND NOT new_one_waits);

-- name: LockExpiredRepresentatives :many
-- The same for representatives. Their account is locked, as in LockAccount.
SELECT id FROM accounts WHERE id IN (
    SELECT representative_id FROM current_documents
    WHERE has_expired AND verification_status = 'verified' AND NOT new_one_waits)
FOR NO KEY UPDATE;

-- name: ExpireRepresentatives :execrows
UPDATE representatives SET verification_status = 'expired' WHERE account_id = ANY(@ids::uuid[]) AND account_id IN (
    SELECT representative_id FROM current_documents
    WHERE has_expired AND verification_status = 'verified' AND NOT new_one_waits);

-- name: TakeExpiryNotice :one
-- Finds one person to tell that their document has expired, and saves that they were told.
UPDATE identity_checks SET expiry_notified_at = now()
FROM (
    SELECT check_id, account_id FROM current_documents
    WHERE verification_status = 'expired' AND expiry_notified_at IS NULL AND NOT new_one_waits
    ORDER BY expires_on LIMIT 1
) AS due
WHERE identity_checks.id = due.check_id
RETURNING due.account_id;

-- name: TakeDocumentReminder :one
-- Finds one person to remind before the document expires, and saves that they were. While
-- an officer checks something, they can't send a new document, so they are reminded later.
UPDATE identity_checks SET expiry_reminded_at = now()
FROM (
    SELECT check_id, account_id FROM current_documents
    WHERE verification_status = 'verified' AND expiry_reminded_at IS NULL AND NOT in_review
        AND expires_on <= (now() AT TIME ZONE 'UTC')::date + sqlc.arg(days)::int
    ORDER BY expires_on LIMIT 1
) AS due
WHERE identity_checks.id = due.check_id
RETURNING due.account_id;
