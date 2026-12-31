-- Who reads that an invitation is closed (M5-10, DEC-059). This adds only a view, so no data
-- can be lost.

-- +goose Up

-- candidate_id is the side that is told "This candidate is no longer looking": never the one
-- who found a match, because only that candidate closes invitations.
CREATE VIEW closed_invitations AS
SELECT invitations.id AS invitation_id, told.id AS candidate_id
FROM invitations
JOIN invitation_events AS events ON events.invitation_id = invitations.id AND events.new_status = 'closed'
JOIN candidates AS told ON told.id IN (invitations.sender_id, invitations.recipient_id)
    AND told.account_id <> events.account_id;

-- +goose Down
DROP VIEW closed_invitations;
