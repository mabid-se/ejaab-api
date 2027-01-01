-- An invitation without an answer expires, and after two of them the recipient is hidden from
-- the sender (M5-07, DEC-056).

-- +goose Up

-- After how many days: a whole number from 1 to 365.
INSERT INTO settings (key, value) VALUES ('invitation_expiry_days', '90');

-- candidate_id is who did not answer. The view exclusions treats it like a rejection, because
-- it does that with every kind except 'not_interested'. Only this kind has no account: the
-- system did it.
ALTER TABLE relationship_events
    DROP CONSTRAINT relationship_events_kind_check,
    ADD CONSTRAINT relationship_events_kind_check CHECK (kind IN (
        'blocked', 'hidden_from', 'rejected', 'connection_ended', 'not_interested', 'invitations_expired')),
    ALTER COLUMN account_id DROP NOT NULL,
    ADD CONSTRAINT relationship_events_account_did_it CHECK ((account_id IS NULL) = (kind = 'invitations_expired'));

-- +goose Down
-- This shows the people again who were hidden because two invitations expired. Only use it on
-- a test database.
DELETE FROM relationship_events WHERE kind = 'invitations_expired';
ALTER TABLE relationship_events
    DROP CONSTRAINT relationship_events_account_did_it,
    ALTER COLUMN account_id SET NOT NULL,
    DROP CONSTRAINT relationship_events_kind_check,
    ADD CONSTRAINT relationship_events_kind_check CHECK (kind IN (
        'blocked', 'hidden_from', 'rejected', 'connection_ended', 'not_interested'));
DELETE FROM settings WHERE key = 'invitation_expiry_days';
