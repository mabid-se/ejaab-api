-- The short introduction that a sender can add to an invitation (M5-03, DEC-058).

-- +goose Up

-- NULL means no note. Postgres counts characters here, not bytes.
ALTER TABLE invitations ADD COLUMN note TEXT CHECK (char_length(note) BETWEEN 1 AND 300);

-- +goose Down
-- This deletes all notes. Only use it on a test database.
ALTER TABLE invitations DROP COLUMN note;
