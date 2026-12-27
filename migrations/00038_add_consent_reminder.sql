-- A representative is reminded when the candidate has not finished the consent step
-- (M2-22, DEC-048).

-- +goose Up

-- After how many days: a whole number from 1 to 90.
INSERT INTO settings (key, value) VALUES ('consent_reminder_days', '14');

-- When the reminder for this link was sent. Empty means not yet.
ALTER TABLE links ADD COLUMN reminded_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE links DROP COLUMN reminded_at;
DELETE FROM settings WHERE key = 'consent_reminder_days';
