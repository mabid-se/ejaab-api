-- Whether an account is for a candidate or a representative (S1.3.1).

-- +goose Up

-- Empty until the user chooses, after their first login.
ALTER TABLE accounts ADD COLUMN type TEXT CHECK (type IN ('candidate', 'representative'));

-- +goose Down
ALTER TABLE accounts DROP COLUMN type;
