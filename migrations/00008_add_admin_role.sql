-- What each admin may do (M1-14, DEC-103). The Go code says which role gets
-- which permission.

-- +goose Up

-- Every admin that exists today is the owner's own, so they become super admins.
-- The default is only for them: it is removed again, so a new admin without a
-- role is refused.
ALTER TABLE admin_users ADD COLUMN role TEXT NOT NULL DEFAULT 'super_admin' CHECK (role IN
    ('super_admin', 'admin', 'senior_moderator', 'moderator', 'verification_officer', 'support'));
ALTER TABLE admin_users ALTER COLUMN role DROP DEFAULT;

-- +goose Down
ALTER TABLE admin_users DROP COLUMN role;
