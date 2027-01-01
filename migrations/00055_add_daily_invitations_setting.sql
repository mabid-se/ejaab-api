-- How many invitations a candidate and their representatives can send together each day
-- (M5-02, DEC-055, DEC-117): a whole number from 1 to 100.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('daily_invitations', '30');

-- +goose Down
DELETE FROM settings WHERE key = 'daily_invitations';
