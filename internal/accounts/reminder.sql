-- name: TakeConsentReminder :one
-- Finds one representative to remind, and saves that they were. Only the newest link of a
-- candidate counts. After the candidate joined, only the representative they agreed to is
-- reminded, not someone who was invited later.
UPDATE links SET reminded_at = now()
FROM (
    SELECT links.id, representative_links.account_id
    FROM links
    JOIN candidates ON candidates.id = links.candidate_id
    JOIN representative_links
        ON representative_links.candidate_id = candidates.id AND representative_links.status = 'active'
    WHERE links.kind = 'consent' AND links.reminded_at IS NULL
        AND links.created_at <= now() - make_interval(days => sqlc.arg(days)::int)
        AND NOT EXISTS (
            SELECT 1 FROM links AS newer
            WHERE newer.candidate_id = links.candidate_id AND newer.kind = 'consent' AND newer.created_at > links.created_at)
        AND candidates.deleted_at IS NULL
        AND (candidates.account_id IS NULL OR EXISTS (
            SELECT 1 FROM consents
            WHERE consents.candidate_id = candidates.id AND consents.representative_id = representative_links.account_id))
        AND NOT EXISTS (
            SELECT 1 FROM identity_files
            WHERE identity_files.candidate_id = candidates.id AND selfie_file IS NOT NULL)
    ORDER BY links.created_at LIMIT 1
) AS due
WHERE links.id = due.id
RETURNING due.account_id;
