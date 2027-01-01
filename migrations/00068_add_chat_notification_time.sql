-- When an account was last notified of a new message in a chat (M6-11).

-- +goose Up

-- Empty when the account opened the chat since then. Until that, or for 24 hours, it gets no
-- other notification for this chat.
ALTER TABLE chat_members ADD COLUMN notified_at TIMESTAMPTZ;

-- The notification comes before the message reaches a phone, so a row can now exist without it.
ALTER TABLE chat_members
    ALTER COLUMN delivered_position DROP NOT NULL,
    ALTER COLUMN delivered_at DROP NOT NULL,
    ADD CONSTRAINT chat_members_delivered_has_time CHECK ((delivered_position IS NULL) = (delivered_at IS NULL)),
    ADD CONSTRAINT chat_members_read_has_delivered CHECK (read_position IS NULL OR delivered_position IS NOT NULL);

-- +goose Down
-- This deletes the times. Only use it on a test database.
DELETE FROM chat_members WHERE delivered_position IS NULL;
ALTER TABLE chat_members
    DROP CONSTRAINT chat_members_read_has_delivered,
    DROP CONSTRAINT chat_members_delivered_has_time,
    ALTER COLUMN delivered_at SET NOT NULL,
    ALTER COLUMN delivered_position SET NOT NULL,
    DROP COLUMN notified_at;
