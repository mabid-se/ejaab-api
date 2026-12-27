-- name: ListPushTokens :many
-- Expo accepts at most 100 notifications in one request.
SELECT token FROM push_tokens
JOIN sessions ON sessions.id = session_id JOIN accounts ON accounts.id = account_id
WHERE sessions.account_id = $1 AND expires_at > now() AND deleted_at IS NULL
ORDER BY push_tokens.created_at DESC LIMIT 100;

-- name: DeletePushToken :exec
DELETE FROM push_tokens WHERE token = $1;

-- name: GetAccountEmail :one
SELECT email FROM accounts WHERE id = $1 AND deleted_at IS NULL;
