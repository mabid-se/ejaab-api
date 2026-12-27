-- name: AddHistory :exec
-- Run this in the same transaction as the change, so there is never one without the other.
INSERT INTO profile_history (candidate_id, account_id, action, fields) VALUES ($1, $2, $3, $4);

-- name: StartChangeNotice :execrows
-- Changes one row if the candidate must hear about a change now, and none if they heard
-- about one in the last hour.
UPDATE candidates SET changes_notified_at = now()
WHERE id = $1 AND (changes_notified_at IS NULL OR changes_notified_at <= now() - interval '1 hour');

-- name: ListHistory :many
-- Whoever is not a representative is the candidate. Removed representatives stay in the
-- list. concat_ws leaves out an empty surname.
SELECT profile_history.created_at, profile_history.action, profile_history.fields,
    (representatives.account_id IS NULL)::boolean AS is_candidate,
    (CASE WHEN representatives.account_id IS NULL
        THEN concat_ws(' ', candidates.first_name, candidates.last_name)
        ELSE concat_ws(' ', representatives.first_name, representatives.last_name) END)::text AS name
FROM profile_history
JOIN candidates ON candidates.id = profile_history.candidate_id
LEFT JOIN representatives ON representatives.account_id = profile_history.account_id
WHERE profile_history.candidate_id = $1
ORDER BY profile_history.created_at DESC, profile_history.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountHistory :one
SELECT count(*) FROM profile_history WHERE candidate_id = $1;
