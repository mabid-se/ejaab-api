-- Who can send a candidate invitations (M2-11, DEC-053): anyone verified, or only
-- people who meet their Mandatory preferences.

-- +goose Up

-- Every candidate, also those who already exist, starts with the stricter answer.
ALTER TABLE candidates
    ADD COLUMN who_can_invite TEXT NOT NULL DEFAULT 'meets_mandatory'
        CHECK (who_can_invite IN ('anyone_verified', 'meets_mandatory'));

-- +goose Down
ALTER TABLE candidates DROP COLUMN who_can_invite;
