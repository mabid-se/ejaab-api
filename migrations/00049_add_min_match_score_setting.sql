-- The lowest match score that may be recommended (M4-07, DEC-121): a percentage, as a
-- whole number from 0 to 100.

-- +goose Up
INSERT INTO settings (key, value) VALUES ('min_match_score', '40');

-- +goose Down
DELETE FROM settings WHERE key = 'min_match_score';
