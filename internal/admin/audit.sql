-- name: AddAuditEntry :exec
-- Run this in the same transaction as the action, so there is never one without
-- the other. An empty target or value is saved as NULL.
INSERT INTO audit_log (admin_id, action, target, old_value, new_value)
VALUES (@admin_id, @action, nullif(@target::text, ''), nullif(@old_value::text, ''), nullif(@new_value::text, ''));

-- name: ListAuditEntries :many
-- Removed admins are not left out: their old entries must stay readable.
-- A filter that is NULL is not used. Keep the filters the same as in the count.
SELECT audit_log.id, audit_log.created_at, admin_id, email, action, target, old_value, new_value
FROM audit_log JOIN admin_users ON admin_users.id = admin_id
WHERE (sqlc.narg(by_admin)::uuid IS NULL OR admin_id = sqlc.narg(by_admin))
  AND (sqlc.narg(only_action)::text IS NULL OR action = sqlc.narg(only_action))
  AND (sqlc.narg(since)::timestamptz IS NULL OR audit_log.created_at >= sqlc.narg(since))
  AND (sqlc.narg(before)::timestamptz IS NULL OR audit_log.created_at < sqlc.narg(before))
ORDER BY audit_log.created_at DESC, audit_log.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountAuditEntries :one
SELECT count(*) FROM audit_log
WHERE (sqlc.narg(by_admin)::uuid IS NULL OR admin_id = sqlc.narg(by_admin))
  AND (sqlc.narg(only_action)::text IS NULL OR action = sqlc.narg(only_action))
  AND (sqlc.narg(since)::timestamptz IS NULL OR audit_log.created_at >= sqlc.narg(since))
  AND (sqlc.narg(before)::timestamptz IS NULL OR audit_log.created_at < sqlc.narg(before));
