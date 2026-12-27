-- How many partner preferences a candidate can have as Mandatory (M2-12, DEC-185):
-- a whole number from 1 to 20.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('max_mandatory_preferences', '5');

-- +goose Down
DELETE FROM settings WHERE key = 'max_mandatory_preferences';
