-- The chats and their text messages (M6-01, DEC-064).

-- +goose Up

-- One chat for each pair of candidates, made when they first connect. It stays when the
-- connection ends, and the same one opens again later. The table connections says if it is open.
CREATE TABLE chats (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id_1  UUID NOT NULL REFERENCES candidates (id), -- the lower ID, so a pair is always the same
    candidate_id_2  UUID NOT NULL REFERENCES candidates (id),
    opened_at       TIMESTAMPTZ NOT NULL DEFAULT now(), -- when the two connected last
    CONSTRAINT chats_lower_id_first CHECK (candidate_id_1 < candidate_id_2),
    CONSTRAINT chats_one_for_each_pair UNIQUE (candidate_id_1, candidate_id_2)
);
CREATE INDEX chats_candidate_2 ON chats (candidate_id_2);

-- The chats once from each side, as in connected_candidates.
CREATE VIEW chat_sides AS
SELECT id AS chat_id, candidate_id_1 AS candidate_id, candidate_id_2 AS other_candidate_id, opened_at FROM chats
UNION ALL
SELECT id, candidate_id_2, candidate_id_1, opened_at FROM chats;

CREATE TABLE messages (
    id           UUID PRIMARY KEY, -- made by the app, so a message that is sent twice is saved once
    chat_id      UUID NOT NULL REFERENCES chats (id),
    candidate_id UUID NOT NULL REFERENCES candidates (id), -- whose side wrote it
    account_id   UUID NOT NULL REFERENCES accounts (id), -- who wrote it
    text         TEXT NOT NULL CHECK (char_length(text) BETWEEN 1 AND 2000),
    position     BIGINT GENERATED ALWAYS AS IDENTITY, -- the order in a chat: two messages can have the same time
    created_at   TIMESTAMPTZ NOT NULL,
    CONSTRAINT messages_position UNIQUE (chat_id, position)
);
CREATE INDEX messages_candidate ON messages (candidate_id);
CREATE INDEX messages_account ON messages (account_id);

-- The people who connected before this migration get their chat too.
INSERT INTO chats (candidate_id_1, candidate_id_2, opened_at)
SELECT least(sender_id, recipient_id), greatest(sender_id, recipient_id), max(created_at)
FROM connections GROUP BY 1, 2;

-- +goose Down
-- This deletes all chats and messages. Only use it on a test database.
DROP TABLE messages;
DROP VIEW chat_sides;
DROP TABLE chats;
