-- Which chats an account put away in its own inbox (M6-08, DEC-075).

-- +goose Up

-- Empty when the chat is in the inbox. A new message empties it again.
ALTER TABLE chat_members ADD COLUMN archived_at TIMESTAMPTZ;

-- +goose Down
-- This deletes which chats are archived. Only use it on a test database.
ALTER TABLE chat_members DROP COLUMN archived_at;
