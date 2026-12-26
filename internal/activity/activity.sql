-- name: LockActivity :exec
-- Lets one request at a time count and save for the same user, or for guests at
-- the same address. The lock ends with the transaction.
SELECT pg_advisory_xact_lock(hashtext('activity:' || sqlc.arg(who)::text));

-- name: GetAnalyticsConsent :one
SELECT analytics_consent FROM accounts WHERE id = $1 AND deleted_at IS NULL;

-- name: CountUserEntries :one
SELECT count(*) FROM activity_events
WHERE account_id = $1 AND kind = 'usage' AND created_at > now() - interval '24 hours';

-- name: CountGuestEntries :one
SELECT count(*) FROM activity_events
WHERE short_ip = $1 AND guest_id IS NOT NULL AND created_at > now() - interval '24 hours';

-- name: CountAgain :execrows
-- Adds 1 to the entry of this clock hour. Changes no row if there is none yet.
-- One of the two IDs is always empty, and an empty ID matches nothing.
UPDATE activity_events SET count = count + 1
WHERE (account_id = $1 OR guest_id = $2) AND kind = 'usage'
  AND name = $3 AND detail IS NOT DISTINCT FROM $4
  AND created_at >= date_trunc('hour', now(), 'UTC');

-- name: CreateUsageEntry :exec
-- The same guest can arrive from two addresses at once, which LockActivity doesn't
-- stop. The second one then counts in the entry of the first.
INSERT INTO activity_events (account_id, guest_id, name, detail, device, country, city, short_ip, kind)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'usage')
ON CONFLICT (guest_id, account_id, name, detail, date_trunc('hour', created_at AT TIME ZONE 'UTC')) WHERE kind = 'usage'
DO UPDATE SET count = activity_events.count + 1;

-- name: CreateLoginEntry :exec
-- now() is the start of the transaction, and it is also the time that a new
-- account gets. So the two are equal only if this login created the account.
INSERT INTO activity_events (account_id, name, device, country, city, short_ip, kind)
SELECT accounts.id, CASE WHEN accounts.created_at = now() THEN 'signed_up' ELSE 'logged_in' END, $2, $3, $4, $5, 'safety'
FROM accounts WHERE accounts.id = $1;
