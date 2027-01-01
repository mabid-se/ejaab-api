-- The history of invitations and connections (M5-11, DEC-017, DEC-050).

-- +goose Up

-- Every status that an invitation ever got. The API only adds rows, in the same transaction
-- as the change itself.
CREATE TABLE invitation_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id UUID NOT NULL REFERENCES invitations (id),
    old_status    TEXT, -- empty when the invitation was sent
    new_status    TEXT NOT NULL CHECK (new_status IN (
        'pending', 'accepted', 'rejected', 'withdrawn', 'expired', 'closed')),
    account_id    UUID REFERENCES accounts (id), -- who did it: a candidate's own, or a representative's. Empty for the system
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT invitation_events_sent_is_first CHECK ((old_status IS NULL) = (new_status = 'pending')),
    CONSTRAINT invitation_events_is_a_change CHECK (old_status <> new_status)
);
CREATE INDEX invitation_events_invitation ON invitation_events (invitation_id);
CREATE INDEX invitation_events_account ON invitation_events (account_id);

-- The invitations from before this table. Until now, the API could only send them.
INSERT INTO invitation_events (invitation_id, new_status, account_id, created_at)
SELECT id, 'pending', account_id, created_at FROM invitations;

-- Who undid it: the candidate, or a representative whose invitation undid it (M5-05).
-- Not filled for "Not interested", which is not in the history.
ALTER TABLE relationship_events ADD COLUMN undone_account_id UUID REFERENCES accounts (id);
CREATE INDEX relationship_events_undone_account ON relationship_events (undone_account_id);

-- What each candidate may read in their own history. What the other side did is only here
-- when they sent or accepted an invitation, so nobody learns of a rejection or a block.
-- account_id is empty when the other side or the system did it.
CREATE VIEW invitation_history AS
-- The side that sent the invitation.
SELECT events.id, invitations.sender_id AS candidate_id, invitations.recipient_id AS other_candidate_id, events.created_at,
    CASE events.new_status WHEN 'pending' THEN 'invitation_sent' ELSE 'invitation_' || events.new_status END AS action,
    CASE WHEN events.new_status <> 'accepted' THEN events.account_id END AS account_id
FROM invitation_events AS events
JOIN invitations ON invitations.id = events.invitation_id
JOIN candidates AS sender ON sender.id = invitations.sender_id
WHERE events.new_status IN ('pending', 'accepted', 'withdrawn', 'expired')
    OR (events.new_status = 'closed' AND events.account_id = sender.account_id) -- only who found a match closes it
UNION ALL
-- The side that received it.
SELECT events.id, invitations.recipient_id, invitations.sender_id, events.created_at,
    CASE events.new_status WHEN 'pending' THEN 'invitation_received' ELSE 'invitation_' || events.new_status END,
    CASE WHEN events.new_status <> 'pending' THEN events.account_id END
FROM invitation_events AS events
JOIN invitations ON invitations.id = events.invitation_id
JOIN candidates AS recipient ON recipient.id = invitations.recipient_id
WHERE events.new_status IN ('pending', 'accepted', 'rejected', 'expired')
    OR (events.new_status = 'closed' AND events.account_id = recipient.account_id)
UNION ALL
-- What the candidate did about a person. A rejection is above already.
SELECT id, candidate_id, other_candidate_id, created_at, kind, account_id
FROM relationship_events WHERE kind IN ('connection_ended', 'blocked', 'hidden_from')
UNION ALL
SELECT id, candidate_id, other_candidate_id, undone_at,
    CASE kind WHEN 'blocked' THEN 'unblocked' ELSE 'shown_to' END, undone_account_id
FROM relationship_events WHERE kind IN ('blocked', 'hidden_from') AND undone_at IS NOT NULL;

-- +goose Down
-- This deletes the history of all invitations. Only use it on a test database.
DROP VIEW invitation_history;
ALTER TABLE relationship_events DROP COLUMN undone_account_id;
DROP TABLE invitation_events;
