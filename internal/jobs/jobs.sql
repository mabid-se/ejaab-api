-- name: AddJob :exec
-- Does nothing if the job is already in the table.
INSERT INTO jobs (name, next_run) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING;

-- name: LockDueJob :one
-- Finds no row if the job is not due yet, or if another server is running it: SKIP
-- LOCKED passes over a locked row instead of waiting for it.
SELECT failures, last_alert FROM jobs WHERE name = $1 AND next_run <= sqlc.arg(now)
FOR UPDATE SKIP LOCKED;

-- name: SaveJobSuccess :exec
UPDATE jobs SET next_run = $2, failures = 0, last_success = sqlc.arg(now) WHERE name = $1;

-- name: SaveJobFailure :exec
UPDATE jobs SET next_run = $2, failures = $3, last_alert = $4 WHERE name = $1;

-- name: ListSuperAdminEmails :many
SELECT email FROM admin_users WHERE role = 'super_admin' AND deleted_at IS NULL ORDER BY email;
