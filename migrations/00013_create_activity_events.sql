-- What users and website visitors do (M1-19, DEC-119, DEC-126).

-- +goose Up

CREATE TABLE activity_events (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Who did it: a user or a website visitor, never both.
    account_id UUID REFERENCES accounts (id),
    guest_id   UUID,
    name       TEXT NOT NULL,
    -- Usage events need consent. Safety events are always recorded (DEC-181).
    kind       TEXT NOT NULL CHECK (kind IN ('usage', 'safety')),
    detail     TEXT, -- which screen or action, for the events that have one
    count      INTEGER NOT NULL DEFAULT 1, -- how many times in this clock hour
    device     TEXT CHECK (length(device) <= 200),
    country    TEXT, -- approximate, from the internet address
    city       TEXT,
    short_ip   TEXT NOT NULL, -- shortened, never the full internet address
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(account_id, guest_id) = 1)
);

-- One usage entry per person, event and detail in each clock hour. Postgres
-- normally treats two empty values as different, and NULLS NOT DISTINCT changes that.
CREATE UNIQUE INDEX activity_events_one_per_hour ON activity_events
    (guest_id, account_id, name, detail, date_trunc('hour', created_at AT TIME ZONE 'UTC'))
    NULLS NOT DISTINCT WHERE kind = 'usage';

-- For one user's activity, and for the daily limits.
CREATE INDEX activity_events_account_id ON activity_events (account_id, created_at);
CREATE INDEX activity_events_guest_short_ip ON activity_events (short_ip, created_at) WHERE guest_id IS NOT NULL;

-- +goose Down
DROP TABLE activity_events;
