-- The invitations that candidates send to each other (M5-01, DEC-053).

-- +goose Up

CREATE TABLE invitations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sender_id    UUID NOT NULL REFERENCES candidates (id),
    recipient_id UUID NOT NULL REFERENCES candidates (id),
    account_id   UUID NOT NULL REFERENCES accounts (id), -- who sent it: the sender's own, or a representative's
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending', 'accepted', 'rejected', 'withdrawn', 'expired', 'closed')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(), -- when it was sent
    answered_at  TIMESTAMPTZ, -- when it stopped being pending, also without an answer
    CONSTRAINT invitations_two_people CHECK (sender_id <> recipient_id),
    CONSTRAINT invitations_answered_has_a_time CHECK ((status = 'pending') = (answered_at IS NULL))
);
-- One pending invitation between two people, whoever sent it: least and greatest put the
-- two IDs in the same order for both directions.
CREATE UNIQUE INDEX invitations_one_pending
    ON invitations (least(sender_id, recipient_id), greatest(sender_id, recipient_id)) WHERE status = 'pending';
CREATE INDEX invitations_sender ON invitations (sender_id);
CREATE INDEX invitations_recipient ON invitations (recipient_id);
CREATE INDEX invitations_account ON invitations (account_id);

-- +goose Down
-- This deletes all invitations. Only use it on a test database.
DROP TABLE invitations;
