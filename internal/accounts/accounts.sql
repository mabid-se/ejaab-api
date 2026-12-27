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

-- name: SaveCandidate :exec
-- If the account already has details, the new ones replace them. Hijab is only
-- for women and beard only for men, so a corrected gender empties both answers.
INSERT INTO candidates (account_id, gender, date_of_birth) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE
SET gender = excluded.gender, date_of_birth = excluded.date_of_birth,
    hijab = CASE WHEN candidates.gender = excluded.gender THEN candidates.hijab END,
    beard = CASE WHEN candidates.gender = excluded.gender THEN candidates.beard END;

-- name: RemoveWrongGenderPreferences :exec
-- Only a man can prefer a hijab and only a woman a beard, so a corrected gender
-- removes that preference.
DELETE FROM preferences USING candidates
WHERE candidates.id = preferences.candidate_id AND candidates.account_id = $1
    AND preferences.field = CASE candidates.gender WHEN 'male' THEN 'beard' ELSE 'hijab' END;

-- name: LockAccount :one
-- FOR UPDATE makes any other request that locks this account wait until this
-- transaction ends, so the type can't change while details are being saved.
SELECT type FROM accounts WHERE id = $1 AND deleted_at IS NULL FOR UPDATE;

-- name: HasCandidate :one
SELECT EXISTS (SELECT 1 FROM candidates WHERE account_id = $1);

-- name: SetAnalyticsConsent :execrows
-- Only the latest answer is kept, with the time it was given.
UPDATE accounts SET analytics_consent = $2, analytics_consent_at = now()
WHERE id = $1 AND deleted_at IS NULL;
