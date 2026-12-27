-- name: GetIdentityFiles :one
SELECT * FROM identity_files WHERE candidate_id = $1;

-- name: SaveIdentityFiles :exec
INSERT INTO identity_files (
    candidate_id, document_type, document_country, front_file, back_file, selfie_file, sent_at
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (candidate_id) DO UPDATE
SET document_type = excluded.document_type, document_country = excluded.document_country,
    front_file = excluded.front_file, back_file = excluded.back_file, selfie_file = excluded.selfie_file,
    sent_at = excluded.sent_at;
