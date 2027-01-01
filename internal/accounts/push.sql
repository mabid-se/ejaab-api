-- name: GetNotificationSettings :one
SELECT notify_messages, notify_invitations, notify_reminders FROM accounts WHERE id = $1 AND deleted_at IS NULL;

-- name: SaveNotificationSettings :execrows
UPDATE accounts SET notify_messages = $2, notify_invitations = $3, notify_reminders = $4
WHERE id = $1 AND deleted_at IS NULL;

-- name: LockSession :one
-- Finds the login only if it belongs to this account and has not ended. FOR UPDATE
-- makes a second request of the same login wait for the first one.
SELECT sessions.id FROM sessions JOIN accounts ON accounts.id = account_id
WHERE sessions.refresh_token_hash = $1 AND sessions.account_id = $2 AND expires_at > now() AND deleted_at IS NULL
FOR UPDATE OF sessions;

-- name: DeleteOldPushToken :exec
-- Expo can give a phone a new token. Then the old one of this login is not used any more.
DELETE FROM push_tokens WHERE session_id = $1 AND token <> $2;

-- name: SavePushToken :exec
-- A phone that someone else used now belongs only to this login.
INSERT INTO push_tokens (token, session_id) VALUES ($1, $2)
ON CONFLICT (token) DO UPDATE SET session_id = excluded.session_id;
