-- The countries where people can register (DEC-174): two-letter country codes
-- (ISO 3166-1) in capitals, separated by commas, e.g. 'PK,GB'.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('open_markets', 'PK');

-- +goose Down
DELETE FROM settings WHERE key = 'open_markets';
