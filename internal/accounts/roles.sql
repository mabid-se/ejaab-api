-- name: ListRepresentatives :many
-- Everyone who has access or waits, and the invitations that still work. An invitation
-- has no person yet, so its name and relationship are empty.
SELECT links.id, links.account_id, links.relationship, links.role, links.permissions, links.status,
    representatives.first_name, representatives.last_name
FROM representative_links AS links LEFT JOIN representatives ON representatives.account_id = links.account_id
WHERE links.candidate_id = $1 AND (links.status IN ('waiting', 'active') OR links.status = 'invited' AND EXISTS (
    SELECT 1 FROM links AS invitations
    WHERE invitations.representative_link_id = links.id AND used_at IS NULL AND expires_at > now()))
ORDER BY links.created_at, links.id;

-- name: SaveRole :exec
UPDATE representative_links SET role = $2, permissions = $3 WHERE id = $1;

-- name: InviteRepresentative :one
INSERT INTO representative_links (candidate_id, role, permissions, status) VALUES ($1, $2, $3, 'invited')
RETURNING id;

-- name: CreateInvitationLink :one
INSERT INTO links (kind, candidate_id, representative_link_id, token_hash, expires_at)
VALUES ('representative', $1, $2, $3, clock_timestamp() + interval '14 days')
RETURNING expires_at;

-- name: AcceptInvitation :exec
-- The person has no access until the candidate confirms.
UPDATE representative_links SET status = 'waiting', account_id = $2, relationship = $3 WHERE id = $1;

-- name: ConfirmRepresentative :exec
UPDATE representative_links SET status = 'active' WHERE id = $1;

-- name: EndRepresentative :exec
UPDATE representative_links SET status = 'ended', ended_at = now() WHERE id = $1;

-- name: CloseInvitationLink :exec
UPDATE links SET used_at = now() WHERE representative_link_id = $1 AND used_at IS NULL;
