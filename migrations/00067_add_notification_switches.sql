-- Which notifications each account wants, also as an email (M6-11). All other kinds always arrive.

-- +goose Up
ALTER TABLE accounts
    ADD COLUMN notify_messages BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN notify_invitations BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN notify_reminders BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
-- This deletes the choices. Only use it on a test database.
ALTER TABLE accounts
    DROP COLUMN notify_messages,
    DROP COLUMN notify_invitations,
    DROP COLUMN notify_reminders;
