-- Who is connected with whom, after an accepted invitation (M5-04, DEC-046). The chat of M6
-- belongs to a connection.

-- +goose Up

CREATE TABLE connections (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id UUID NOT NULL UNIQUE REFERENCES invitations (id), -- the accepted one
    sender_id     UUID NOT NULL REFERENCES candidates (id), -- who sent that invitation
    recipient_id  UUID NOT NULL REFERENCES candidates (id), -- who accepted it
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at      TIMESTAMPTZ, -- empty while they are connected
    CONSTRAINT connections_two_people CHECK (sender_id <> recipient_id)
);
-- One open connection between two people, in either direction, as in invitations_one_pending.
CREATE UNIQUE INDEX connections_one_open
    ON connections (least(sender_id, recipient_id), greatest(sender_id, recipient_id)) WHERE ended_at IS NULL;
CREATE INDEX connections_sender ON connections (sender_id);
CREATE INDEX connections_recipient ON connections (recipient_id);

-- The open connections, once from each side, so no query has to look in both directions.
CREATE VIEW connected_candidates AS
SELECT id, sender_id AS candidate_id, recipient_id AS other_candidate_id, created_at
FROM connections WHERE ended_at IS NULL
UNION ALL
SELECT id, recipient_id, sender_id, created_at
FROM connections WHERE ended_at IS NULL;

-- +goose Down
-- This deletes all connections. Only use it on a test database.
DROP VIEW connected_candidates;
DROP TABLE connections;
