-- Whoever has not answered an invitation is reminded twice (M5-06, DEC-066).

-- +goose Up

-- After how many days each: a whole number from 1 to 90.
INSERT INTO settings (key, value) VALUES ('invitation_reminder_days', '7'), ('invitation_second_reminder_days', '30');

-- When the recipient was reminded. Empty means not yet. When both are due at the same time,
-- one reminder fills both.
ALTER TABLE invitations
    ADD COLUMN reminded_at TIMESTAMPTZ,
    ADD COLUMN second_reminded_at TIMESTAMPTZ,
    ADD CONSTRAINT invitations_second_reminder_is_last CHECK (second_reminded_at IS NULL OR reminded_at IS NOT NULL);

-- +goose Down
ALTER TABLE invitations DROP COLUMN second_reminded_at, DROP COLUMN reminded_at;
DELETE FROM settings WHERE key IN ('invitation_reminder_days', 'invitation_second_reminder_days');
