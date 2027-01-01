-- name: LockPair :exec
-- Makes any other request that also locks one of these two people wait until this transaction
-- ends. Always in the order of the IDs, so two requests can't wait for each other forever.
SELECT 1 FROM candidates WHERE id = ANY(@ids::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: SendInvitation :one
-- Also adds it to the history. It is one statement, so both are saved or neither.
WITH sent AS (
    INSERT INTO invitations (sender_id, recipient_id, account_id, note) VALUES ($1, $2, $3, $4)
    RETURNING id, status, account_id, created_at
), recorded AS (
    INSERT INTO invitation_events (invitation_id, new_status, account_id, created_at)
    SELECT id, status, account_id, created_at FROM sent
)
SELECT id FROM sent;

-- name: CountInvitationsSince :one
-- How many this candidate and the representatives sent from this moment on. Withdrawn and
-- answered ones count too.
SELECT count(*) FROM invitations WHERE sender_id = @sender_id AND created_at >= @since;

-- name: GetInvitation :one
SELECT sender_id, recipient_id FROM invitations WHERE id = $1;

-- name: AnswerInvitation :execrows
-- Gives a pending invitation its new status, and adds that to the history. Returns 0 when it
-- was not pending any more.
WITH answered AS (
    UPDATE invitations SET status = @status::text, answered_at = now()
    WHERE invitations.id = @id AND invitations.status = 'pending' RETURNING invitations.id
)
INSERT INTO invitation_events (invitation_id, old_status, new_status, account_id)
SELECT answered.id, 'pending', @status::text, @account_id::uuid FROM answered;

-- name: CloseInvitations :exec
-- Closes every pending invitation from or to a candidate who found a match, and adds that to
-- the history.
WITH closed AS (
    UPDATE invitations SET status = 'closed', answered_at = now()
    WHERE status = 'pending' AND (sender_id = @candidate_id::uuid OR recipient_id = @candidate_id::uuid) RETURNING invitations.id
)
INSERT INTO invitation_events (invitation_id, old_status, new_status, account_id)
SELECT closed.id, 'pending', 'closed', @account_id::uuid FROM closed;

-- name: SaveRelationshipEvent :exec
-- Saves a rejection, a block, a hide, or that two invitations expired. From now on, the
-- other person can't find this candidate: the view exclusions reads this. What counts already
-- stays as it is.
INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id) VALUES ($1, $2, $3, $4)
ON CONFLICT (candidate_id, other_candidate_id, kind) WHERE undone_at IS NULL DO NOTHING;

-- name: UndoRelationshipEvent :exec
-- Undoes a block or a hide. The row stays as history.
UPDATE relationship_events SET undone_at = now(), undone_account_id = @account_id::uuid
WHERE candidate_id = @candidate_id AND other_candidate_id = @other_candidate_id AND kind = @kind AND undone_at IS NULL;

-- name: ListExcludedPeople :many
-- One page of the people whom this candidate blocked or hides from, the newest first. Also
-- whoever is not available now, so the candidate can undo it. The app shows only the first name.
SELECT events.other_candidate_id, events.created_at, coalesce(other.first_name, '')::text AS first_name
FROM relationship_events AS events
JOIN candidates AS other ON other.id = events.other_candidate_id AND other.deleted_at IS NULL
WHERE events.candidate_id = @candidate_id AND events.kind = @kind AND events.undone_at IS NULL
ORDER BY events.created_at DESC, events.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountExcludedPeople :one
SELECT count(*)
FROM relationship_events AS events
JOIN candidates AS other ON other.id = events.other_candidate_id AND other.deleted_at IS NULL
WHERE events.candidate_id = @candidate_id AND events.kind = @kind AND events.undone_at IS NULL;

-- name: MayExclude :one
-- Whether this candidate may block or hide from someone: whom they can open, with whom they
-- ever had an invitation, or whom they blocked or hide from already.
SELECT (EXISTS (SELECT 1 FROM viewable_candidates WHERE viewer_id = @candidate_id::uuid AND viewable_candidates.candidate_id = @other_candidate_id::uuid)
    OR EXISTS (SELECT 1 FROM invitations
        WHERE (sender_id = @candidate_id::uuid AND recipient_id = @other_candidate_id::uuid)
            OR (sender_id = @other_candidate_id::uuid AND recipient_id = @candidate_id::uuid))
    OR EXISTS (SELECT 1 FROM relationship_events AS events
        WHERE events.candidate_id = @candidate_id::uuid AND events.other_candidate_id = @other_candidate_id::uuid
            AND events.kind = @kind::text AND events.undone_at IS NULL))::boolean;

-- name: UndoBeforeInviting :exec
-- Whoever invites someone wants to be found by them again, so everything the sender did about
-- that person stops counting. A block must be undone by hand first. The rows stay as history,
-- which needs no account for "Not interested".
UPDATE relationship_events SET undone_at = now(),
    undone_account_id = CASE WHEN kind <> 'not_interested' THEN @account_id::uuid END
WHERE candidate_id = @sender_id AND other_candidate_id = @recipient_id AND undone_at IS NULL AND kind <> 'blocked';

-- name: Connect :one
-- Connects the two people of an invitation.
INSERT INTO connections (invitation_id, sender_id, recipient_id)
SELECT invitations.id, invitations.sender_id, invitations.recipient_id FROM invitations WHERE invitations.id = $1
RETURNING connections.id;

-- name: GetConnection :one
-- The two people of a connection, also when it ended.
SELECT sender_id, recipient_id FROM connections WHERE id = $1;

-- name: EndConnection :execrows
-- Ends the open connection between these two people, or only the one with this ID, and saves
-- who ended it: the view exclusions reads that. Returns 0 when there is none.
WITH ended AS (
    UPDATE connections SET ended_at = now()
    WHERE ended_at IS NULL AND (sqlc.narg(id)::uuid IS NULL OR connections.id = sqlc.narg(id)::uuid)
        AND ((sender_id = @candidate_id::uuid AND recipient_id = @other_candidate_id::uuid)
            OR (sender_id = @other_candidate_id::uuid AND recipient_id = @candidate_id::uuid))
    RETURNING connections.id
)
INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
SELECT @candidate_id::uuid, @other_candidate_id::uuid, 'connection_ended', @account_id::uuid FROM ended;

-- name: ListAccountsToTell :many
-- Who hears that an invitation was accepted: the candidate who sent it, and the
-- representative who did it for them, if they still have access.
SELECT candidates.account_id::uuid
FROM invitations JOIN candidates ON candidates.id = invitations.sender_id
WHERE invitations.id = @id AND candidates.account_id IS NOT NULL
UNION
SELECT links.account_id::uuid
FROM invitations JOIN representative_links AS links
    ON links.candidate_id = invitations.sender_id AND links.account_id = invitations.account_id
WHERE invitations.id = @id AND links.status = 'active';

-- name: ListConnections :many
-- One page of the open connections of this candidate, the newest first, or only the one with
-- this ID. Whoever is not available now is left out.
SELECT connected.id, connected.other_candidate_id, connected.created_at, sides.chat_id
FROM connected_candidates AS connected
JOIN chat_sides AS sides
    ON sides.candidate_id = connected.candidate_id AND sides.other_candidate_id = connected.other_candidate_id
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = connected.candidate_id AND viewable.candidate_id = connected.other_candidate_id
WHERE connected.candidate_id = @candidate_id::uuid
    AND (sqlc.narg(id)::uuid IS NULL OR connected.id = sqlc.narg(id)::uuid)
ORDER BY connected.created_at DESC, connected.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountConnections :one
SELECT count(*)
FROM connected_candidates AS connected
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = connected.candidate_id AND viewable.candidate_id = connected.other_candidate_id
WHERE connected.candidate_id = $1;

-- name: ListSentInvitations :many
-- One page of the pending and expired invitations of this sender, the newest first, or only
-- the one with this ID. A rejected one stays in the list while that rejection counts, and is
-- then never available, so it looks like a pending one to somebody who hid their profile. One
-- that the other side closed stays too, also when they look for someone again. The name and
-- relationship are empty when the candidate sent it. concat_ws leaves out an empty surname.
-- The relationship is the one from when it was sent.
SELECT invitations.id, invitations.recipient_id, invitations.created_at, invitations.note,
    (CASE WHEN invitations.status = 'closed' THEN 'closed'
        WHEN EXISTS (SELECT 1 FROM viewable_candidates AS viewable
            WHERE viewable.viewer_id = invitations.sender_id AND viewable.candidate_id = invitations.recipient_id) THEN invitations.status
        ELSE 'unavailable' END)::text AS shown_status,
    concat_ws(' ', representatives.first_name, representatives.last_name)::text AS representative,
    coalesce((SELECT links.relationship FROM representative_links AS links
        WHERE links.candidate_id = invitations.sender_id AND links.account_id = invitations.account_id
            AND links.created_at <= invitations.created_at
        ORDER BY links.created_at DESC LIMIT 1), '')::text AS relationship
FROM invitations
LEFT JOIN representatives ON representatives.account_id = invitations.account_id
WHERE invitations.sender_id = @sender_id::uuid
    AND (invitations.status IN ('pending', 'expired') OR (invitations.status = 'rejected' AND EXISTS (
        SELECT 1 FROM relationship_events AS events
        WHERE events.candidate_id = invitations.recipient_id AND events.other_candidate_id = invitations.sender_id
            AND events.kind = 'rejected' AND events.undone_at IS NULL
            AND events.created_at <= invitations.answered_at)) -- not an older one, which was undone
        OR EXISTS (SELECT 1 FROM closed_invitations AS closed
            WHERE closed.invitation_id = invitations.id AND closed.candidate_id = invitations.sender_id))
    AND (sqlc.narg(id)::uuid IS NULL OR invitations.id = sqlc.narg(id)::uuid)
ORDER BY invitations.created_at DESC, invitations.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountSentInvitations :one
-- The same invitations as in ListSentInvitations.
SELECT count(*) FROM invitations
WHERE invitations.sender_id = $1
    AND (invitations.status IN ('pending', 'expired') OR (invitations.status = 'rejected' AND EXISTS (
        SELECT 1 FROM relationship_events AS events
        WHERE events.candidate_id = invitations.recipient_id AND events.other_candidate_id = invitations.sender_id
            AND events.kind = 'rejected' AND events.undone_at IS NULL
            AND events.created_at <= invitations.answered_at))
        OR EXISTS (SELECT 1 FROM closed_invitations AS closed
            WHERE closed.invitation_id = invitations.id AND closed.candidate_id = invitations.sender_id));

-- name: ListReceivedInvitations :many
-- One page of the pending invitations to this recipient, the newest first, and of those that
-- the sender closed. A pending one from a sender who is not available now is left out. Only
-- the first name of a representative: the sender may hide the surname, and it is often the same.
SELECT invitations.id, invitations.sender_id, invitations.status, invitations.created_at, invitations.note,
    coalesce(representatives.first_name, '')::text AS representative,
    coalesce((SELECT links.relationship FROM representative_links AS links
        WHERE links.candidate_id = invitations.sender_id AND links.account_id = invitations.account_id
            AND links.created_at <= invitations.created_at
        ORDER BY links.created_at DESC LIMIT 1), '')::text AS relationship
FROM invitations
LEFT JOIN representatives ON representatives.account_id = invitations.account_id
WHERE invitations.recipient_id = @recipient_id::uuid
    AND ((invitations.status = 'pending' AND EXISTS (SELECT 1 FROM viewable_candidates AS viewable
            WHERE viewable.viewer_id = invitations.recipient_id AND viewable.candidate_id = invitations.sender_id))
        OR EXISTS (SELECT 1 FROM closed_invitations AS closed
            WHERE closed.invitation_id = invitations.id AND closed.candidate_id = invitations.recipient_id))
ORDER BY invitations.created_at DESC, invitations.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountReceivedInvitations :one
-- The same invitations as in ListReceivedInvitations.
SELECT count(*) FROM invitations
WHERE invitations.recipient_id = $1
    AND ((invitations.status = 'pending' AND EXISTS (SELECT 1 FROM viewable_candidates AS viewable
            WHERE viewable.viewer_id = invitations.recipient_id AND viewable.candidate_id = invitations.sender_id))
        OR EXISTS (SELECT 1 FROM closed_invitations AS closed
            WHERE closed.invitation_id = invitations.id AND closed.candidate_id = invitations.recipient_id));

-- name: ListInvitationHistory :many
-- One page of the history of this candidate, the newest first. account_id is who reads it:
-- only the candidate sees whom they blocked or hid from. Those people keep their name, as in
-- the list of blocked people. Anyone else who is not available now has no ID and an empty name.
SELECT history.created_at, history.action::text AS action,
    -- The person of this side who did it. The name is empty for the other side and the system.
    coalesce(history.account_id = me.account_id, false)::boolean AS by_candidate,
    (CASE WHEN history.account_id = me.account_id THEN concat_ws(' ', me.first_name, me.last_name)
        ELSE concat_ws(' ', representatives.first_name, representatives.last_name) END)::text AS by_name,
    other.id AS other_id, coalesce(other.first_name, '')::text AS other_name
FROM invitation_history AS history
JOIN candidates AS me ON me.id = history.candidate_id
LEFT JOIN representatives ON representatives.account_id = history.account_id
LEFT JOIN candidates AS other ON other.id = history.other_candidate_id AND other.deleted_at IS NULL
    AND (history.action IN ('blocked', 'unblocked', 'hidden_from', 'shown_to')
        OR EXISTS (SELECT 1 FROM viewable_candidates AS viewable
            WHERE viewable.viewer_id = me.id AND viewable.candidate_id = other.id))
WHERE history.candidate_id = @candidate_id::uuid
    AND (me.account_id = @account_id::uuid OR history.action NOT IN ('blocked', 'unblocked', 'hidden_from', 'shown_to'))
ORDER BY history.created_at DESC, history.id, history.action
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountInvitationHistory :one
SELECT count(*)
FROM invitation_history AS history
JOIN candidates AS me ON me.id = history.candidate_id
WHERE history.candidate_id = @candidate_id::uuid
    AND (me.account_id = @account_id::uuid OR history.action NOT IN ('blocked', 'unblocked', 'hidden_from', 'shown_to'));

-- name: ListPeopleToRemind :many
-- Everyone with a pending invitation that is due for a reminder, with those invitations,
-- whoever waits longest first. Left out are senders who are not available to them now, and
-- people who were already reminded today.
SELECT recipients.account_id::uuid AS account_id, array_agg(invitations.id)::uuid[] AS invitation_ids
FROM invitations
JOIN candidates AS recipients ON recipients.id = invitations.recipient_id
JOIN accounts ON accounts.id = recipients.account_id
WHERE invitations.status = 'pending' AND invitations.second_reminded_at IS NULL
    AND ((invitations.reminded_at IS NULL AND invitations.created_at <= @first_before)
        OR invitations.created_at <= @second_before)
    AND recipients.deleted_at IS NULL AND accounts.deleted_at IS NULL
    AND EXISTS (SELECT 1 FROM viewable_candidates AS viewable
        WHERE viewable.viewer_id = invitations.recipient_id AND viewable.candidate_id = invitations.sender_id)
    AND NOT EXISTS (SELECT 1 FROM invitations AS others
        WHERE others.recipient_id = invitations.recipient_id
            AND greatest(others.reminded_at, others.second_reminded_at) >= @day_start)
GROUP BY recipients.account_id
ORDER BY min(invitations.created_at);

-- name: SaveReminders :execrows
-- Saves that the recipient is reminded of these invitations. Returns 0 when none of them is
-- pending any more. When the second reminder is due, no other one follows.
UPDATE invitations SET reminded_at = coalesce(reminded_at, @now),
    second_reminded_at = CASE WHEN created_at <= @second_before THEN @now::timestamptz END
WHERE id = ANY(@ids::uuid[]) AND status = 'pending';

-- name: ListInvitationsToExpire :many
-- The pending invitations that were sent at this moment or before, the oldest first.
SELECT id, sender_id, recipient_id FROM invitations
WHERE status = 'pending' AND created_at <= @sent_before
ORDER BY created_at, id;

-- name: CountExpiredInvitations :one
-- How many invitations from this sender to this recipient expired since the recipient last
-- invited the sender, or accepted an invitation from them. Only one can be pending between
-- two people, so the time of sending also tells which one ended first.
SELECT count(*) FROM invitations AS expired
WHERE expired.sender_id = @sender_id AND expired.recipient_id = @recipient_id AND expired.status = 'expired'
    AND NOT EXISTS (SELECT 1 FROM invitations AS later
        WHERE later.created_at > expired.created_at
            AND ((later.sender_id = expired.recipient_id AND later.recipient_id = expired.sender_id)
                OR (later.sender_id = expired.sender_id AND later.recipient_id = expired.recipient_id AND later.status = 'accepted')));
