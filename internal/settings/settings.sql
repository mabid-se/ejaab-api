-- name: GetSetting :one
SELECT value FROM settings WHERE key = $1;

-- name: ListSettings :many
SELECT key, value, updated_at FROM settings ORDER BY key;

-- name: LockSetting :one
-- FOR UPDATE makes changes to the same setting wait for each other, so each one
-- sees the value that the last one saved.
SELECT key, value, updated_at FROM settings WHERE key = $1 FOR UPDATE;

-- name: ChangeSetting :one
-- clock_timestamp() is the moment of the change. now() would be the start of the
-- transaction, which can be earlier if it had to wait for another one.
UPDATE settings SET value = $2, updated_at = clock_timestamp() WHERE key = $1
RETURNING key, value, updated_at;
