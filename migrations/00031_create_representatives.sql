-- A representative, such as a father, makes a draft profile for a candidate (M2-17,
-- DEC-046, DEC-048).

-- +goose Up

-- A draft has no account until the candidate joins. A cancelled draft gets a deleted
-- time: nobody sees it any more, and M7-10 deletes it for good after 1 year.
ALTER TABLE candidates
    ALTER COLUMN account_id DROP NOT NULL,
    ADD COLUMN deleted_at TIMESTAMPTZ;

-- The representative's own name.
CREATE TABLE representatives (
    account_id UUID PRIMARY KEY REFERENCES accounts (id),
    first_name TEXT NOT NULL,
    last_name  TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Who manages which profile. A link that ended stays, so we know who had access.
CREATE TABLE representative_links (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    account_id   UUID NOT NULL REFERENCES representatives (account_id),
    relationship TEXT NOT NULL CHECK (relationship IN (
        'father', 'mother', 'brother', 'sister', 'uncle', 'aunt', 'grandparent', 'guardian', 'other_relative', 'friend')),
    role         TEXT NOT NULL CHECK (role IN ('full_manager', 'assistant', 'wali')),
    status       TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'ended')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at     TIMESTAMPTZ,
    CONSTRAINT representative_links_ended_has_a_time CHECK ((status = 'ended') = (ended_at IS NOT NULL))
);
CREATE INDEX representative_links_candidate_id ON representative_links (candidate_id);
-- One active candidate for each representative, until M15-01 (DEC-131).
CREATE UNIQUE INDEX representative_links_one_active ON representative_links (account_id) WHERE status = 'active';

-- +goose Down
DROP TABLE representative_links;
DROP TABLE representatives;
-- This stops with an error if there are drafts, so they are never deleted by accident.
ALTER TABLE candidates
    ALTER COLUMN account_id SET NOT NULL,
    DROP COLUMN deleted_at;
