-- When a candidate was last online, and the switch for it (M6-03, DEC-063, DEC-064). Who is
-- online now is only in the memory of the server.

-- +goose Up

-- On for everyone at first. Off hides online, last seen and typing from the others.
ALTER TABLE candidates ADD COLUMN online_status BOOLEAN NOT NULL DEFAULT true;

-- When their last phone left, or when one came, in case the server stops in between. Empty
-- until the first time.
ALTER TABLE candidates ADD COLUMN last_seen_at TIMESTAMPTZ;

-- +goose Down
-- This deletes the choices and times. Only use it on a test database.
ALTER TABLE candidates DROP COLUMN last_seen_at;
ALTER TABLE candidates DROP COLUMN online_status;
