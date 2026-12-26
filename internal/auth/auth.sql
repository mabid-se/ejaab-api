-- name: CreateLoginCode :one
INSERT INTO login_codes (email, code_hash, ip, for_admin) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: CreateAccount :exec
-- Does nothing if the email already has an account.
INSERT INTO accounts (email) VALUES ($1) ON CONFLICT (email) DO NOTHING;

-- name: GetAccountID :one
SELECT id FROM accounts WHERE email = $1 AND deleted_at IS NULL;

-- name: CreateSession :exec
INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
VALUES ($1, $2, now() + interval '90 days');

-- name: GetNewestLoginCode :one
-- FOR UPDATE makes a second login with the same code wait for the first one,
-- so a code can't be used twice at the same moment.
SELECT id, code_hash, wrong_tries, used_at,
       (created_at < now() - interval '10 minutes')::boolean AS expired
FROM login_codes WHERE email = $1 AND for_admin = $2
ORDER BY created_at DESC LIMIT 1
FOR UPDATE;

-- name: AddWrongTry :exec
UPDATE login_codes SET wrong_tries = wrong_tries + 1 WHERE id = $1;

-- name: MarkLoginCodeUsed :exec
UPDATE login_codes SET used_at = now() WHERE id = $1;

-- name: LockLoginCodes :exec
-- Lets one code request at a time count and save, so two requests can't both
-- take the last free place. The lock ends with the transaction.
SELECT pg_advisory_xact_lock(hashtext('login_codes'));

-- name: DeleteOldLoginCodes :exec
DELETE FROM login_codes WHERE created_at < now() - interval '24 hours';

-- name: ListRecentLoginCodes :many
SELECT email, ip, floor(extract(epoch FROM clock_timestamp() - created_at))::integer AS age_seconds
FROM login_codes
WHERE created_at > clock_timestamp() - interval '1 hour' AND (email = $1 OR ip = $2) AND for_admin = $3
ORDER BY created_at DESC;

-- name: DeleteLoginCode :exec
DELETE FROM login_codes WHERE id = $1;

-- name: IsAdmin :one
SELECT EXISTS (SELECT 1 FROM admin_users WHERE email = $1 AND deleted_at IS NULL);

-- name: RefreshSession :one
-- Checks the token and restarts its 90 days in one command, so a logout at the
-- same moment can't be undone. Finds no row if the user must log in again.
UPDATE sessions SET expires_at = now() + interval '90 days'
FROM accounts
WHERE refresh_token_hash = $1 AND expires_at > now()
  AND accounts.id = account_id AND deleted_at IS NULL
RETURNING account_id;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE refresh_token_hash = $1;

-- name: GetAccountIDByGoogleID :one
SELECT id FROM accounts WHERE google_id = sqlc.arg(google_id)::text AND deleted_at IS NULL;

-- name: ConnectGoogle :one
-- Finds no row if the account is already connected to another Google account.
UPDATE accounts SET google_id = sqlc.arg(google_id)::text
WHERE email = $1 AND deleted_at IS NULL AND (google_id IS NULL OR google_id = sqlc.arg(google_id)::text)
RETURNING id;

-- name: GetAccountIDByAppleID :one
SELECT id FROM accounts WHERE apple_id = sqlc.arg(apple_id)::text AND deleted_at IS NULL;

-- name: ConnectApple :one
-- Finds no row if the account is already connected to another Apple account.
UPDATE accounts SET apple_id = sqlc.arg(apple_id)::text
WHERE email = $1 AND deleted_at IS NULL AND (apple_id IS NULL OR apple_id = sqlc.arg(apple_id)::text)
RETURNING id;
