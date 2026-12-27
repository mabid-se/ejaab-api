-- How many photos a candidate can have (M2-13): a whole number from 1 to 20.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('max_photos', '16');

-- +goose Down
DELETE FROM settings WHERE key = 'max_photos';
