-- The earlier texts of edited messages (M6-07, DEC-062, DEC-074).

-- +goose Up

-- Kept for reports. Users never see them.
CREATE TABLE message_versions (
    message_id   UUID NOT NULL REFERENCES messages (id),
    text         TEXT NOT NULL,
    shown_until  TIMESTAMPTZ NOT NULL, -- when the next text replaced it
    PRIMARY KEY (message_id, shown_until)
);

-- Everyone in the chat sees this label.
ALTER TABLE messages ADD COLUMN edited BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
-- This deletes the earlier texts. Only use it on a test database.
ALTER TABLE messages DROP COLUMN edited;
DROP TABLE message_versions;
