-- The queries about files and checks work for a candidate or a representative. The ID of
-- the other one is then empty, and comparing with an empty value never matches.

-- name: GetIdentityFiles :one
SELECT * FROM identity_files WHERE candidate_id = @candidate_id OR representative_id = @representative_id;

-- name: SaveIdentityFiles :exec
INSERT INTO identity_files (
    candidate_id, representative_id, document_type, document_country, front_file, back_file, selfie_file, sent_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (candidate_id, representative_id) DO UPDATE
SET document_type = excluded.document_type, document_country = excluded.document_country,
    front_file = excluded.front_file, back_file = excluded.back_file, selfie_file = excluded.selfie_file,
    sent_at = excluded.sent_at;

-- name: GetOwnVerification :one
-- The state of a representative. Without a saved name there is no row in representatives.
SELECT accounts.type, (representatives.account_id IS NOT NULL)::boolean AS has_name,
    coalesce(representatives.verification_status, 'not_submitted')::text AS verification_status
FROM accounts LEFT JOIN representatives ON representatives.account_id = accounts.id
WHERE accounts.id = $1 AND accounts.deleted_at IS NULL;
