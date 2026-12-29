-- name: SearchUsers :many
-- Deleted accounts are not left out. The search is a part of a name or email, or a whole
-- ID. strpos gives the place of one text in another, or 0. Unlike LIKE, it treats % and _
-- as normal characters. Keep the conditions the same as in the count.
SELECT accounts.id, accounts.email, accounts.type, accounts.deleted_at,
    candidates.first_name, candidates.last_name,
    representatives.first_name AS representative_first_name, representatives.last_name AS representative_last_name
FROM accounts
LEFT JOIN candidates ON candidates.account_id = accounts.id
LEFT JOIN representatives ON representatives.account_id = accounts.id
WHERE accounts.id = sqlc.narg(id)::uuid OR candidates.id = sqlc.narg(id)::uuid
    OR strpos(accounts.email, lower(@search::text)) > 0
    OR strpos(lower(concat_ws(' ', candidates.first_name, candidates.last_name)), lower(@search::text)) > 0
    OR strpos(lower(concat_ws(' ', representatives.first_name, representatives.last_name)), lower(@search::text)) > 0
ORDER BY accounts.created_at DESC, accounts.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountUsers :one
SELECT count(*)
FROM accounts
LEFT JOIN candidates ON candidates.account_id = accounts.id
LEFT JOIN representatives ON representatives.account_id = accounts.id
WHERE accounts.id = sqlc.narg(id)::uuid OR candidates.id = sqlc.narg(id)::uuid
    OR strpos(accounts.email, lower(@search::text)) > 0
    OR strpos(lower(concat_ws(' ', candidates.first_name, candidates.last_name)), lower(@search::text)) > 0
    OR strpos(lower(concat_ws(' ', representatives.first_name, representatives.last_name)), lower(@search::text)) > 0;

-- name: GetUser :one
-- The account, with what belongs to it. The columns of a candidate are empty for a
-- representative, and the other way round. managed is the profile that a representative
-- manages now.
SELECT accounts.email, accounts.type, accounts.country, accounts.created_at, accounts.deleted_at,
    candidates.id AS candidate_id, candidates.first_name, candidates.last_name, candidates.gender,
    candidates.date_of_birth, candidates.verification_status, candidates.approval_status,
    cities.name AS city,
    EXISTS (SELECT 1 FROM discoverable_candidates WHERE discoverable_candidates.id = candidates.id) AS discoverable,
    representatives.first_name AS representative_first_name, representatives.last_name AS representative_last_name,
    representatives.verification_status AS representative_verification_status,
    links.role, links.relationship,
    managed.id AS managed_id, managed.account_id AS managed_account_id, managed.first_name AS managed_first_name
FROM accounts
LEFT JOIN candidates ON candidates.account_id = accounts.id
LEFT JOIN options AS cities ON cities.id = candidates.city_id
LEFT JOIN representatives ON representatives.account_id = accounts.id
LEFT JOIN representative_links AS links ON links.account_id = accounts.id AND links.status = 'active'
LEFT JOIN candidates AS managed ON managed.id = links.candidate_id
WHERE accounts.id = $1;
