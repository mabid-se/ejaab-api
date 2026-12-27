-- The timetable of the jobs that the server runs by itself (M2-24, DEC-154). A job's
-- row is locked while the job runs, so two servers never run it at the same time.

-- +goose Up
CREATE TABLE jobs (
    name         TEXT PRIMARY KEY, -- the name in the Go code. The server adds the row
    next_run     TIMESTAMPTZ NOT NULL,
    failures     INTEGER NOT NULL DEFAULT 0 CHECK (failures >= 0), -- in a row
    last_success TIMESTAMPTZ, -- empty until it works for the first time
    last_alert   TIMESTAMPTZ  -- the last email to the Super Admins
);

-- +goose Down
DROP TABLE jobs;
