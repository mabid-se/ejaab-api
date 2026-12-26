-- The record of what admins do in the dashboard (M1-15, DEC-105).

-- +goose Up

-- One row per finished action. The API only adds and reads rows. The list of
-- actions is in the Go code, because almost every admin feature adds one.
CREATE TABLE audit_log (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id   UUID NOT NULL REFERENCES admin_users (id), -- who did it
    action     TEXT NOT NULL,
    target     TEXT, -- what was changed, such as the other admin's email
    old_value  TEXT,
    new_value  TEXT,
    -- clock_timestamp() is the moment of the insert. now() would be the start of
    -- the transaction, which can be earlier if it had to wait for another one.
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX audit_log_created_at ON audit_log (created_at);
CREATE INDEX audit_log_admin_id ON audit_log (admin_id, created_at);

-- +goose Down
DROP TABLE audit_log;
