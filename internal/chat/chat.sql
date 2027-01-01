-- name: OpenChat :exec
-- Makes the chat of two people who connect now, or opens the one they had before. Like
-- LockChat, it makes a message that is being sent wait.
INSERT INTO chats (candidate_id_1, candidate_id_2)
VALUES (least(@one_id::uuid, @other_id::uuid), greatest(@one_id::uuid, @other_id::uuid))
ON CONFLICT (candidate_id_1, candidate_id_2) DO UPDATE SET opened_at = now();

-- name: LockChat :exec
-- Makes a message in the chat of these two people wait until this transaction ends, so that
-- none is saved after the end of their connection.
SELECT 1 FROM chats
WHERE candidate_id_1 = least(@one_id::uuid, @other_id::uuid) AND candidate_id_2 = greatest(@one_id::uuid, @other_id::uuid)
FOR NO KEY UPDATE;

-- name: LockChatToSend :exec
-- Makes other messages in this chat wait, and the end or the start of the connection too.
SELECT 1 FROM chats WHERE id = $1 FOR NO KEY UPDATE;

-- name: GetOtherCandidate :one
-- The other person in a chat of this candidate. No row means that it is not their chat.
SELECT other_candidate_id FROM chat_sides WHERE chat_id = $1 AND candidate_id = $2;

-- name: FindChat :one
-- The chat of these two people.
SELECT chat_id FROM chat_sides WHERE candidate_id = @one_id AND other_candidate_id = @other_id;

-- name: GetOtherState :one
-- What decides the status of the chat of these two people. Live means verified, approved and not
-- deleted. Whoever is only hidden or found a match is still live (M5-09).
SELECT (other.deleted_at IS NOT NULL OR accounts.deleted_at IS NOT NULL)::boolean AS is_deleted,
    EXISTS (SELECT 1 FROM live_candidates AS live WHERE live.id = other.id) AS is_live,
    EXISTS (SELECT 1 FROM connected_candidates AS connected
        WHERE connected.candidate_id = @candidate_id::uuid AND connected.other_candidate_id = other.id) AS is_connected
FROM candidates AS other JOIN accounts ON accounts.id = other.account_id
WHERE other.id = @other_id;

-- name: ListChats :many
-- One page of the chats of this candidate, the newest activity first, or only the one with
-- this ID. They are those in the inbox of this account, or those that it archived, but the one
-- with an ID is found in both. An ended one stays. The last message is empty before the first one.
-- It is found in two steps, each with an index: the newest own message, and the newest that arrived.
SELECT sides.chat_id, sides.other_candidate_id, coalesce(other.first_name, '')::text AS first_name,
    EXISTS (SELECT 1 FROM connected_candidates AS connected
        WHERE connected.candidate_id = sides.candidate_id AND connected.other_candidate_id = sides.other_candidate_id) AS is_connected,
    (other.deleted_at IS NOT NULL OR accounts.deleted_at IS NOT NULL)::boolean AS is_deleted,
    EXISTS (SELECT 1 FROM live_candidates AS live WHERE live.id = other.id) AS is_live,
    EXISTS (SELECT 1 FROM viewable_candidates AS viewable
        WHERE viewable.viewer_id = sides.candidate_id AND viewable.candidate_id = sides.other_candidate_id) AS is_viewable,
    (SELECT count(*) FROM arrived_messages AS arrived WHERE arrived.chat_id = sides.chat_id
        AND arrived.candidate_id <> sides.candidate_id
        AND arrived.position > coalesce(mine.read_position, 0)) AS unread,
    newest.id AS message_id, newest.candidate_id AS message_candidate_id, newest.account_id AS message_account_id, newest.text AS message_text,
    newest.created_at AS message_created_at, newest.position AS message_position, newest.opened_at AS message_opened_at,
    newest.edited AS message_edited,
    receipts.delivered_position, receipts.shows_read,
    other.account_id AS other_account_id, other.online_status, other.last_seen_at,
    (mine.archived_at IS NOT NULL)::boolean AS is_archived
FROM chat_sides AS sides
LEFT JOIN chat_members AS mine ON mine.chat_id = sides.chat_id AND mine.account_id = @account_id::uuid
JOIN candidates AS other ON other.id = sides.other_candidate_id
JOIN accounts ON accounts.id = other.account_id
JOIN chat_receipts AS receipts ON receipts.chat_id = sides.chat_id AND receipts.candidate_id = sides.candidate_id
LEFT JOIN messages AS newest ON newest.chat_id = sides.chat_id
    AND newest.position = greatest(
        (SELECT max(messages.position) FROM messages
            WHERE messages.chat_id = sides.chat_id AND messages.candidate_id = sides.candidate_id),
        (SELECT max(arrived.position) FROM arrived_messages AS arrived WHERE arrived.chat_id = sides.chat_id))
WHERE sides.candidate_id = @candidate_id::uuid
    AND CASE WHEN sqlc.narg(id)::uuid IS NULL THEN (mine.archived_at IS NOT NULL) = @archived::boolean
        ELSE sides.chat_id = sqlc.narg(id)::uuid END
ORDER BY greatest(sides.opened_at, newest.created_at) DESC, sides.chat_id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountChats :one
-- How many chats ListChats finds on all its pages.
SELECT count(*) FROM chat_sides AS sides
LEFT JOIN chat_members AS mine ON mine.chat_id = sides.chat_id AND mine.account_id = @account_id::uuid
WHERE sides.candidate_id = @candidate_id::uuid AND (mine.archived_at IS NOT NULL) = @archived::boolean;

-- name: ArchiveChat :exec
-- Puts the chat away in the inbox of this account. There is no row yet if no message arrived.
INSERT INTO chat_members (chat_id, account_id, archived_at) VALUES ($1, $2, now())
ON CONFLICT (chat_id, account_id) DO UPDATE SET archived_at = excluded.archived_at
WHERE chat_members.archived_at IS NULL;

-- name: UnarchiveChat :exec
UPDATE chat_members SET archived_at = NULL WHERE chat_id = $1 AND account_id = $2;

-- name: UnarchiveForEveryone :exec
-- A new message brings the chat back to the inbox of everyone in it.
UPDATE chat_members SET archived_at = NULL WHERE chat_id = $1 AND archived_at IS NOT NULL;

-- name: GetMessage :one
SELECT * FROM messages WHERE id = $1;

-- name: FindMessage :one
-- A message as this side may see it. No row also means an image of the other side that was not delivered.
SELECT * FROM messages
WHERE messages.id = @id AND messages.chat_id = @chat_id
    AND (messages.candidate_id = @candidate_id OR EXISTS (SELECT 1 FROM arrived_messages AS arrived WHERE arrived.id = messages.id));

-- name: ListMessages :many
-- The newest messages of a chat that this side may see, or those before a position.
SELECT * FROM messages
WHERE messages.chat_id = @chat_id
    AND (messages.candidate_id = @candidate_id OR EXISTS (SELECT 1 FROM arrived_messages AS arrived WHERE arrived.id = messages.id))
    AND (sqlc.narg(before)::bigint IS NULL OR messages.position < sqlc.narg(before)::bigint)
ORDER BY messages.position DESC LIMIT @page_size::bigint;

-- name: ListMessageSenders :many
-- The representative who wrote each of these messages. One that the candidate wrote has no row.
-- The relationship is the one from when it was sent, also after the access ended, as in
-- ListSentInvitations.
SELECT messages.id, representatives.first_name, representatives.last_name,
    coalesce((SELECT links.relationship FROM representative_links AS links
        WHERE links.candidate_id = messages.candidate_id AND links.account_id = messages.account_id
            AND links.created_at <= messages.created_at
        ORDER BY links.created_at DESC LIMIT 1), '')::text AS relationship
FROM messages
JOIN representatives ON representatives.account_id = messages.account_id
WHERE messages.id = ANY(@ids::uuid[]);

-- name: SaveMessage :one
-- Returns no row when another message has this ID already. clock_timestamp is the time now:
-- now() is when the transaction started, which can be before the message that it waited for.
INSERT INTO messages (id, chat_id, candidate_id, account_id, text, created_at)
VALUES ($1, $2, $3, $4, $5, clock_timestamp())
ON CONFLICT (id) DO NOTHING RETURNING *;

-- name: SaveVersion :exec
-- Keeps the text that a message has now. EditMessage comes next.
INSERT INTO message_versions (message_id, text, shown_until)
SELECT id, text, clock_timestamp() FROM messages WHERE id = $1;

-- name: EditMessage :one
UPDATE messages SET text = @text::text, edited = true WHERE id = @id RETURNING *;

-- name: GetFirstText :one
-- The text that an edited message was sent with.
SELECT text FROM message_versions WHERE message_id = $1 ORDER BY shown_until LIMIT 1;

-- name: LockSender :exec
-- Makes other messages of this account wait, in all its chats, so that they are counted one by
-- one. It is released when the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('messages:' || sqlc.arg(account_id)::uuid::text));

-- name: CountSentMessages :one
-- How many messages this account sent since two moments, in all its chats. Each edit counts as one
-- more. Only a message of the last 3 hours can be edited, so older ones are not searched for edits.
-- An image counts when it was sent, not when a moderator approved it.
SELECT count(*) AS since_day, count(*) FILTER (WHERE sent.at > @minute_ago::timestamptz) AS since_minute
FROM (
    SELECT coalesce(images.sent_at, messages.created_at) AS at FROM messages
    LEFT JOIN chat_images AS images ON images.message_id = messages.id
    WHERE messages.account_id = @account_id
    UNION ALL
    SELECT versions.shown_until FROM messages
    JOIN message_versions AS versions ON versions.message_id = messages.id
    WHERE messages.account_id = @account_id AND messages.created_at > @day_ago::timestamptz - interval '3 hours'
) AS sent
WHERE sent.at > @day_ago::timestamptz;

-- name: ListChatAccounts :many
-- Who gets the live events of this chat now, and on which side each one is: both candidates, and
-- each representative who may read it, when both the representative and the candidate are verified.
-- may_send is about the permission: a candidate always has it.
SELECT candidates.account_id::uuid AS account_id, sides.candidate_id, true AS is_candidate, true AS may_send
FROM chat_sides AS sides
JOIN candidates ON candidates.id = sides.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE sides.chat_id = $1
UNION ALL
SELECT accounts.id, sides.candidate_id, false, 'send_messages' = ANY(links.permissions)
FROM chat_sides AS sides
JOIN candidates ON candidates.id = sides.candidate_id AND candidates.deleted_at IS NULL
    AND candidates.verification_status = 'verified'
JOIN representative_links AS links ON links.candidate_id = sides.candidate_id AND links.status = 'active'
    AND 'read_conversations' = ANY(links.permissions)
JOIN representatives ON representatives.account_id = links.account_id AND representatives.verification_status = 'verified'
JOIN accounts ON accounts.id = links.account_id AND accounts.deleted_at IS NULL
WHERE sides.chat_id = $1;

-- name: GetChatReceipts :one
-- What this side may know about its own messages.
SELECT * FROM chat_receipts WHERE chat_id = $1 AND candidate_id = $2;

-- name: SaveDelivered :many
-- Saves that the messages of the other side up to this position reached this account. Returns
-- the newest one of each chat where that is new. The order of the chats is always the same, or
-- two phones that load them at the same moment could block each other.
INSERT INTO chat_members (chat_id, account_id, delivered_position, delivered_at)
SELECT chats.id, @account_id::uuid, newest.position, now()
FROM chats
CROSS JOIN LATERAL (SELECT arrived.position FROM arrived_messages AS arrived
    WHERE arrived.chat_id = chats.id AND arrived.candidate_id <> @candidate_id::uuid AND arrived.position <= @position::bigint
    ORDER BY arrived.position DESC LIMIT 1) AS newest
WHERE chats.id = ANY(@chat_ids::uuid[])
ORDER BY chats.id
ON CONFLICT (chat_id, account_id) DO UPDATE
SET delivered_position = excluded.delivered_position, delivered_at = excluded.delivered_at
WHERE coalesce(chat_members.delivered_position, 0) < excluded.delivered_position
RETURNING chat_id, (SELECT messages.id FROM messages
    WHERE messages.chat_id = chat_members.chat_id AND messages.position = chat_members.delivered_position)::uuid AS message_id;

-- name: SaveRead :one
-- Saves that this account read the messages of the other side up to this position, and returns
-- the newest one. No row means that it read them before. SaveDelivered comes first.
UPDATE chat_members SET read_position = newest.position, read_at = now()
FROM (SELECT arrived.id, arrived.position FROM arrived_messages AS arrived
    WHERE arrived.chat_id = @chat_id::uuid AND arrived.candidate_id <> @candidate_id::uuid AND arrived.position <= @position::bigint
    ORDER BY arrived.position DESC LIMIT 1) AS newest
WHERE chat_members.chat_id = @chat_id::uuid AND chat_members.account_id = @account_id::uuid
    AND coalesce(chat_members.read_position, 0) < newest.position
RETURNING newest.id;

-- name: SaveNotified :execrows
-- Saves that this account is notified of a new message now. It changes no row if it was already,
-- and did not open the chat since then, in the last 24 hours. The switch is checked in notify,
-- but here too: otherwise a notification that nobody got would hold back the next one.
INSERT INTO chat_members (chat_id, account_id, notified_at)
SELECT @chat_id::uuid, accounts.id, now() FROM accounts WHERE accounts.id = @account_id::uuid AND notify_messages
ON CONFLICT (chat_id, account_id) DO UPDATE SET notified_at = excluded.notified_at
WHERE chat_members.notified_at IS NULL OR chat_members.notified_at <= now() - interval '24 hours';

-- name: ClearNotified :exec
-- The account opened the chat, so the next message may notify it again.
UPDATE chat_members SET notified_at = NULL WHERE chat_id = $1 AND account_id = $2;

-- name: OpenMessages :exec
-- Keeps the first time at which the candidate opened each message of the other side.
UPDATE messages SET opened_at = now()
WHERE messages.chat_id = @chat_id AND messages.candidate_id <> @candidate_id AND messages.position <= @position::bigint
    AND messages.opened_at IS NULL
    AND EXISTS (SELECT 1 FROM arrived_messages AS arrived WHERE arrived.id = messages.id);

-- name: SaveLastSeen :exec
UPDATE candidates SET last_seen_at = now() WHERE account_id = $1 AND deleted_at IS NULL;

-- name: ListPresenceChats :many
-- The open chats of the candidate with this account, and what the other side may see there. A
-- representative has none, because only their typing is shown. Nor has a candidate who is not live.
SELECT sides.chat_id, sides.candidate_id, candidates.online_status, candidates.last_seen_at
FROM candidates
JOIN live_candidates AS live ON live.id = candidates.id
JOIN chat_sides AS sides ON sides.candidate_id = candidates.id
JOIN connected_candidates AS connected ON connected.candidate_id = sides.candidate_id
    AND connected.other_candidate_id = sides.other_candidate_id
WHERE candidates.account_id = $1;

-- name: ListOwnChats :many
-- Every chat of the candidate with this account, also an ended one.
SELECT sides.chat_id, sides.candidate_id FROM candidates
JOIN chat_sides AS sides ON sides.candidate_id = candidates.id
WHERE candidates.account_id = $1 AND candidates.deleted_at IS NULL;

-- name: GetTypist :one
-- Who types in this chat, if they may write there now and don't hide it. The name is empty for
-- the candidate. The switch is only about the candidate's own typing. Both candidates must be live.
SELECT sides.candidate_id, representatives.first_name, links.relationship
FROM chat_sides AS sides
JOIN connected_candidates AS connected ON connected.candidate_id = sides.candidate_id
    AND connected.other_candidate_id = sides.other_candidate_id
JOIN live_candidates AS live ON live.id = sides.candidate_id
JOIN live_candidates AS other_live ON other_live.id = sides.other_candidate_id
JOIN candidates ON candidates.id = sides.candidate_id
JOIN accounts ON accounts.id = @account_id::uuid AND accounts.deleted_at IS NULL
LEFT JOIN representative_links AS links ON links.candidate_id = candidates.id AND links.account_id = accounts.id
    AND links.status = 'active' AND 'send_messages' = ANY(links.permissions)
LEFT JOIN representatives ON representatives.account_id = links.account_id AND representatives.verification_status = 'verified'
WHERE sides.chat_id = @chat_id
    AND ((candidates.account_id = accounts.id AND candidates.online_status) OR representatives.account_id IS NOT NULL);

-- name: SaveChatImage :exec
INSERT INTO chat_images (message_id, file, status, sent_at) VALUES ($1, $2, $3, $4);

-- name: CountSentImages :one
-- How many images this account sent since this moment, in all its chats, also rejected ones.
SELECT count(*) FROM chat_images AS images JOIN messages ON messages.id = images.message_id
WHERE messages.account_id = @account_id AND images.sent_at > @since::timestamptz;

-- name: ListImagesOfMessages :many
-- The image of each of these messages. A text has no row.
SELECT * FROM chat_images WHERE message_id = ANY(@ids::uuid[]);

-- name: GetChatOfImage :one
SELECT messages.chat_id, sides.candidate_id, sides.other_candidate_id FROM chat_images AS images
JOIN messages ON messages.id = images.message_id
JOIN chat_sides AS sides ON sides.chat_id = messages.chat_id AND sides.candidate_id = messages.candidate_id
WHERE images.message_id = $1;

-- name: GetImageStatus :one
-- Read this after LockChatToSend, to see what happened while it waited.
SELECT status FROM chat_images WHERE message_id = $1;

-- name: DecideChatImage :exec
UPDATE chat_images SET status = $2, decided_by = $3, decided_at = now() WHERE message_id = $1;

-- name: MoveToEnd :exec
-- An approved image arrives now, so it becomes the newest message of its chat. DEFAULT gives the
-- next position. Nobody has read it, so no chat_members row points to the old one.
UPDATE messages SET position = DEFAULT, created_at = clock_timestamp() WHERE id = $1;
