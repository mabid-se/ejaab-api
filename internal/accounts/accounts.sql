-- name: GetAccountType :one
SELECT type FROM accounts WHERE id = $1 AND deleted_at IS NULL;

-- name: SetAccountType :execrows
-- Returns how many accounts were changed: 0 if the account is deleted.
UPDATE accounts SET type = $2 WHERE id = $1 AND deleted_at IS NULL;
