-- The phones that get notifications (M2-23, DEC-152).

-- +goose Up
CREATE TABLE push_tokens (
    token      TEXT PRIMARY KEY, -- Expo's address of the phone, so a phone has one owner
    -- One phone per login. When the login is deleted, the phone gets no more notifications.
    session_id UUID NOT NULL UNIQUE REFERENCES sessions (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE push_tokens;
