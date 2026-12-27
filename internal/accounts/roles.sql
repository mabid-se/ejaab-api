-- name: ListRepresentatives :many
SELECT links.id, links.relationship, links.role, links.permissions, representatives.first_name, representatives.last_name
FROM representative_links AS links JOIN representatives ON representatives.account_id = links.account_id
WHERE links.candidate_id = $1 AND links.status = 'active'
ORDER BY links.created_at, links.id;

-- name: SaveRole :exec
UPDATE representative_links SET role = $2, permissions = $3 WHERE id = $1;
