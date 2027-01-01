-- Images in chats, and what the check of each one decided (M6-06, DEC-018, DEC-206).

-- +goose Up

-- An image is a message without a text.
ALTER TABLE messages ALTER COLUMN text DROP NOT NULL;

CREATE TABLE chat_images (
    message_id  UUID PRIMARY KEY REFERENCES messages (id),
    file        UUID NOT NULL UNIQUE, -- its name in the bucket for chat images
    -- rejected is for the image itself. not_delivered was approved, but the chat was closed by then.
    status      TEXT NOT NULL CHECK (status IN ('delivered', 'in_review', 'rejected', 'not_delivered')),
    sent_at     TIMESTAMPTZ NOT NULL, -- stays the same when the message gets a new time after a review
    decided_by  UUID REFERENCES admin_users (id), -- empty when the image model decided
    decided_at  TIMESTAMPTZ,
    CONSTRAINT chat_images_decision_is_complete CHECK (
        (decided_by IS NULL) = (decided_at IS NULL)
        AND (status <> 'in_review' OR decided_at IS NULL)
        AND (status <> 'not_delivered' OR decided_at IS NOT NULL))
);
CREATE INDEX chat_images_waiting ON chat_images (sent_at) WHERE status = 'in_review';
CREATE INDEX chat_images_decided_by ON chat_images (decided_by);

-- The messages that the other side gets: all, except images that were not delivered. Whatever the
-- other side reads, counts or is told must come from here.
CREATE VIEW arrived_messages AS
SELECT messages.id, messages.chat_id, messages.candidate_id, messages.position
FROM messages
WHERE NOT EXISTS (SELECT 1 FROM chat_images AS images
    WHERE images.message_id = messages.id AND images.status <> 'delivered');

-- +goose Down
-- This deletes what was decided about the images. Only use it on a test database.
DROP VIEW arrived_messages;
DROP TABLE chat_images;
UPDATE messages SET text = 'Image' WHERE text IS NULL;
ALTER TABLE messages ALTER COLUMN text SET NOT NULL;
