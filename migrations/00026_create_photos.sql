-- The profile photos of a candidate (M2-13, DEC-091, DEC-147). The pictures are in
-- Cloudflare R2. This table holds which ones there are, and their order.

-- +goose Up
CREATE TABLE photos (
    id           UUID PRIMARY KEY, -- also the name of the file in R2
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    position     INTEGER NOT NULL, -- the lowest one is the main photo
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Set when the photo is removed. M7-10 deletes the file later.
    removed_at   TIMESTAMPTZ
);

CREATE INDEX photos_candidate_id ON photos (candidate_id);

-- +goose Down
DROP TABLE photos;
