-- name: ListWaitingImages :many
-- Whoever waits longest is first. Nothing about the chat or the people.
SELECT message_id, sent_at FROM chat_images WHERE status = 'in_review'
ORDER BY sent_at, message_id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountWaitingImages :one
SELECT count(*) FROM chat_images WHERE status = 'in_review';

-- name: GetWaitingImage :one
SELECT file, sent_at FROM chat_images WHERE message_id = $1 AND status = 'in_review';
