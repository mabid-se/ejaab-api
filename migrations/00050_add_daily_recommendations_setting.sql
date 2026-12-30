-- How many people a candidate is recommended each day, at most (M4-11, DEC-100): a whole
-- number from 1 to 20.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('daily_recommendations', '10');

-- +goose Down
DELETE FROM settings WHERE key = 'daily_recommendations';
