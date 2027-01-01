-- Which messages were delivered and read, and the switch for it (M6-02, DEC-063, DEC-064).

-- +goose Up

-- On for everyone at first. Off hides "read" in both directions.
ALTER TABLE candidates ADD COLUMN read_receipts BOOLEAN NOT NULL DEFAULT true;

-- When the other candidate opened it. A representative who reads it doesn't count.
ALTER TABLE messages ADD COLUMN opened_at TIMESTAMPTZ;

-- How far each account has come in a chat: the newest message from the other side that reached
-- one of its phones, and the newest that it read. All earlier ones count too. They only move
-- forward. There is no row before the first message arrives.
CREATE TABLE chat_members (
    chat_id             UUID NOT NULL REFERENCES chats (id),
    account_id          UUID NOT NULL REFERENCES accounts (id),
    delivered_position  BIGINT NOT NULL,
    delivered_at        TIMESTAMPTZ NOT NULL,
    read_position       BIGINT,
    read_at             TIMESTAMPTZ,
    PRIMARY KEY (chat_id, account_id),
    FOREIGN KEY (chat_id, delivered_position) REFERENCES messages (chat_id, position),
    FOREIGN KEY (chat_id, read_position) REFERENCES messages (chat_id, position),
    CONSTRAINT chat_members_read_has_time CHECK ((read_position IS NULL) = (read_at IS NULL)),
    CONSTRAINT chat_members_read_is_delivered CHECK (read_position <= delivered_position)
);
CREATE INDEX chat_members_account ON chat_members (account_id);

-- What each side of a chat may know about its own messages: up to which one they were delivered
-- to the other candidate, and if it sees "read" at all.
CREATE VIEW chat_receipts AS
SELECT sides.chat_id, sides.candidate_id, coalesce(members.delivered_position, 0) AS delivered_position,
    me.read_receipts AND other.read_receipts AS shows_read
FROM chat_sides AS sides
JOIN candidates AS me ON me.id = sides.candidate_id
JOIN candidates AS other ON other.id = sides.other_candidate_id
LEFT JOIN chat_members AS members ON members.chat_id = sides.chat_id AND members.account_id = other.account_id;

-- +goose Down
-- This deletes what was delivered and read. Only use it on a test database.
DROP VIEW chat_receipts;
DROP TABLE chat_members;
ALTER TABLE messages DROP COLUMN opened_at;
ALTER TABLE candidates DROP COLUMN read_receipts;
