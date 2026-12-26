-- name: GetAdmin :one
SELECT id, totp_key FROM admin_users WHERE email = $1 AND deleted_at IS NULL;

-- name: DeleteOldAdminLogins :exec
DELETE FROM admin_logins WHERE created_at < now() - interval '24 hours';

-- name: CreateAdminLogin :exec
INSERT INTO admin_logins (admin_id, token_hash, new_totp_key) VALUES ($1, $2, $3);

-- name: GetAdminLogin :one
-- The key is the admin's own, or the new one during the first setup. It is NULL
-- if the key was reset after step 1. FOR UPDATE makes logins of the same admin
-- wait for each other, so an app code can't be used twice at the same moment.
SELECT admin_logins.id, admin_id, totp_last_step,
       coalesce(totp_key, new_totp_key)::bytea AS totp_key
FROM admin_logins JOIN admin_users ON admin_users.id = admin_id
WHERE token_hash = $1 AND wrong_tries < 5 AND deleted_at IS NULL
  AND admin_logins.created_at > now() - interval '10 minutes'
FOR UPDATE;

-- name: AddWrongAppCode :exec
UPDATE admin_logins SET wrong_tries = wrong_tries + 1 WHERE id = $1;

-- name: SaveAppCodeUse :exec
UPDATE admin_users SET totp_key = $2, totp_last_step = $3 WHERE id = $1;

-- name: DeleteAdminLogin :exec
DELETE FROM admin_logins WHERE id = $1;

-- name: CreateAdminSession :one
INSERT INTO admin_sessions (admin_id, token_hash, expires_at)
VALUES ($1, $2, now() + interval '12 hours') RETURNING expires_at;

-- name: DeleteAdminSession :exec
DELETE FROM admin_sessions WHERE token_hash = $1;

-- name: GetLoggedInAdmin :one
SELECT email, role FROM admin_sessions JOIN admin_users ON admin_users.id = admin_id
WHERE token_hash = $1 AND expires_at > now() AND deleted_at IS NULL;
