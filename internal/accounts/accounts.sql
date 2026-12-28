-- name: GetAccount :one
-- LEFT JOIN also returns an account that has no candidate details yet. Its
-- gender and date of birth are then empty.
SELECT accounts.type, accounts.country, accounts.analytics_consent, candidates.gender, candidates.date_of_birth
FROM accounts LEFT JOIN candidates ON candidates.account_id = accounts.id
WHERE accounts.id = $1 AND accounts.deleted_at IS NULL;

-- name: SetAccountType :exec
UPDATE accounts SET type = $2 WHERE id = $1 AND deleted_at IS NULL;

-- name: SetAccountCountry :execrows
-- execrows returns how many accounts changed: 0 when the account is deleted.
UPDATE accounts SET country = $2 WHERE id = $1 AND deleted_at IS NULL;

-- name: SaveCandidate :one
-- If the account already has details, the new ones replace them. Hijab is only
-- for women and beard only for men, so a corrected gender empties both answers.
INSERT INTO candidates (account_id, gender, date_of_birth) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE
SET gender = excluded.gender, date_of_birth = excluded.date_of_birth,
    hijab = CASE WHEN candidates.gender = excluded.gender THEN candidates.hijab END,
    beard = CASE WHEN candidates.gender = excluded.gender THEN candidates.beard END
RETURNING id;

-- name: RemoveWrongGenderPreferences :exec
-- Only a man can prefer a hijab and only a woman a beard, so a corrected gender
-- removes that preference.
DELETE FROM preferences USING candidates
WHERE candidates.id = preferences.candidate_id AND candidates.id = $1
    AND preferences.field = CASE candidates.gender WHEN 'male' THEN 'beard' ELSE 'hijab' END;

-- name: LockAccount :one
-- FOR NO KEY UPDATE makes any other request that locks this account wait until this
-- transaction ends, so the type can't change while details are being saved. Unlike FOR
-- UPDATE, it lets profile_history point to the account meanwhile. Otherwise two changes
-- by the same person could wait for each other forever.
SELECT type FROM accounts WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE;

-- name: HasDetails :one
-- Whether the user saved details as a candidate, or their name or ID as a representative.
SELECT (EXISTS (SELECT 1 FROM candidates WHERE candidates.account_id = $1)
    OR EXISTS (SELECT 1 FROM representatives WHERE representatives.account_id = $1)
    OR EXISTS (SELECT 1 FROM identity_files WHERE identity_files.representative_id = $1))::boolean;

-- name: SetAnalyticsConsent :execrows
-- Only the latest answer is kept, with the time it was given.
UPDATE accounts SET analytics_consent = $2, analytics_consent_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetVerification :one
-- Who has verified their identity: the user, and the candidate whose profile they may open
-- now. Without a row in candidates, there is no candidate yet.
SELECT accounts.type, (candidates.id IS NOT NULL)::boolean AS has_candidate,
    coalesce(candidates.verification_status = 'verified', false)::boolean AS candidate_verified,
    coalesce(representatives.verification_status = 'verified', false)::boolean AS representative_verified
FROM accounts
LEFT JOIN representatives ON representatives.account_id = accounts.id
LEFT JOIN representative_links AS links ON links.account_id = accounts.id AND links.status = 'active'
LEFT JOIN candidates ON (candidates.account_id = accounts.id OR candidates.id = links.candidate_id)
    AND candidates.deleted_at IS NULL
WHERE accounts.id = $1 AND accounts.deleted_at IS NULL;
