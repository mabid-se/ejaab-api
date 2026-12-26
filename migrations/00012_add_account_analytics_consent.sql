-- Whether we may record how the user uses the app (M1-20).

-- +goose Up

-- The latest answer and when it was given. Both are empty until the user answers,
-- and the check makes sure that one is never saved without the other.
ALTER TABLE accounts
    ADD COLUMN analytics_consent BOOLEAN,
    ADD COLUMN analytics_consent_at TIMESTAMPTZ,
    ADD CHECK ((analytics_consent IS NULL) = (analytics_consent_at IS NULL));

-- +goose Down
ALTER TABLE accounts
    DROP COLUMN analytics_consent_at,
    DROP COLUMN analytics_consent;
