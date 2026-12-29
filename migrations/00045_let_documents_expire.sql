-- A verified person must verify again when their ID document expires, and is reminded
-- before that (M3-11, DEC-098, DEC-196).

-- +goose Up

-- How many days before: a whole number from 1 to 90.
INSERT INTO settings (key, value) VALUES ('document_reminder_days', '30');

-- When each notification about this document was sent. Empty means not yet.
ALTER TABLE identity_checks
    ADD COLUMN expiry_reminded_at TIMESTAMPTZ,
    ADD COLUMN expiry_notified_at TIMESTAMPTZ;

-- The document that proves who a person is now: the one of the newest approved check. A
-- view is a saved query that can be read like a table, so these rules are in one place.
CREATE VIEW current_documents AS
SELECT checks.id AS check_id, checks.candidate_id, checks.representative_id, accounts.id AS account_id,
    coalesce(candidates.verification_status, representatives.verification_status) AS verification_status,
    checks.front_file, checks.expires_on, checks.expiry_reminded_at, checks.expiry_notified_at,
    -- A document is valid up to and including its last day, in UTC.
    coalesce(checks.expires_on < (now() AT TIME ZONE 'UTC')::date, false) AS has_expired,
    open_check.id IS NOT NULL AS in_review,
    -- A changed name can be sent with the same document, and that is not a new one.
    coalesce(open_check.front_file <> checks.front_file, false) AS new_one_waits
FROM identity_checks AS checks
LEFT JOIN candidates ON candidates.id = checks.candidate_id
LEFT JOIN representatives ON representatives.account_id = checks.representative_id
JOIN accounts ON accounts.id = coalesce(candidates.account_id, checks.representative_id) AND accounts.deleted_at IS NULL
LEFT JOIN identity_checks AS open_check ON open_check.status = 'pending'
    AND (open_check.candidate_id = checks.candidate_id OR open_check.representative_id = checks.representative_id)
WHERE checks.status = 'approved' AND candidates.deleted_at IS NULL
    AND NOT EXISTS (
        SELECT 1 FROM identity_checks AS newer
        WHERE (newer.candidate_id = checks.candidate_id OR newer.representative_id = checks.representative_id)
            AND newer.status = 'approved' AND newer.created_at > checks.created_at);

-- +goose Down
DROP VIEW current_documents;
ALTER TABLE identity_checks
    DROP COLUMN expiry_notified_at,
    DROP COLUMN expiry_reminded_at;
DELETE FROM settings WHERE key = 'document_reminder_days';
