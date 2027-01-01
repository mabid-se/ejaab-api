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

-- name: ListChats :many
-- One page of the chats of this candidate, the newest activity first, or only the one with
-- this ID. An ended one stays. The last message is empty before the first one.
SELECT sides.chat_id, sides.other_candidate_id, coalesce(other.first_name, '')::text AS first_name,
    EXISTS (SELECT 1 FROM connected_candidates AS connected
        WHERE connected.candidate_id = sides.candidate_id AND connected.other_candidate_id = sides.other_candidate_id) AS is_open,
    EXISTS (SELECT 1 FROM viewable_candidates AS viewable
        WHERE viewable.viewer_id = sides.candidate_id AND viewable.candidate_id = sides.other_candidate_id) AS is_viewable,
    (SELECT count(*) FROM messages WHERE messages.chat_id = sides.chat_id
        AND messages.candidate_id <> sides.candidate_id) AS unread,
    newest.id AS message_id, newest.candidate_id AS message_candidate_id, newest.text AS message_text,
    newest.created_at AS message_created_at
FROM chat_sides AS sides
JOIN candidates AS other ON other.id = sides.other_candidate_id
LEFT JOIN messages AS newest ON newest.chat_id = sides.chat_id
    AND newest.position = (SELECT max(messages.position) FROM messages WHERE messages.chat_id = sides.chat_id)
WHERE sides.candidate_id = @candidate_id::uuid
    AND (sqlc.narg(id)::uuid IS NULL OR sides.chat_id = sqlc.narg(id)::uuid)
ORDER BY greatest(sides.opened_at, newest.created_at) DESC, sides.chat_id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountChats :one
SELECT count(*) FROM chat_sides WHERE candidate_id = $1;

-- name: GetMessage :one
SELECT * FROM messages WHERE id = $1;

-- name: ListMessages :many
-- The newest messages of a chat, or those before a position.
SELECT * FROM messages
WHERE chat_id = @chat_id AND (sqlc.narg(before)::bigint IS NULL OR position < sqlc.narg(before)::bigint)
ORDER BY position DESC LIMIT @page_size::bigint;

-- name: SaveMessage :one
-- Returns no row when another message has this ID already. clock_timestamp is the time now:
-- now() is when the transaction started, which can be before the message that it waited for.
INSERT INTO messages (id, chat_id, candidate_id, account_id, text, created_at)
VALUES ($1, $2, $3, $4, $5, clock_timestamp())
ON CONFLICT (id) DO NOTHING RETURNING *;

-- name: ListChatAccounts :many
-- Who gets the live events of this chat now, and on which side each one is.
SELECT candidates.account_id::uuid AS account_id, sides.candidate_id
FROM chat_sides AS sides
JOIN candidates ON candidates.id = sides.candidate_id AND candidates.deleted_at IS NULL
JOIN accounts ON accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
WHERE sides.chat_id = $1;
