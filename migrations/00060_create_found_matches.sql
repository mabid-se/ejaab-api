-- Who found their match, and whether Ejaab may contact them about it (M5-10, DEC-059).

-- +goose Up

-- One row for each time that a candidate found a match. The API never deletes one, so the
-- matches can be counted (DEC-130).
CREATE TABLE found_matches (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id     UUID NOT NULL REFERENCES candidates (id),
    met_on_ejaab     BOOLEAN, -- empty when the candidate doesn't say
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    consented_at     TIMESTAMPTZ, -- when they last agreed to be contacted about their story
    consent_ended_at TIMESTAMPTZ, -- empty while that consent counts
    came_back_at     TIMESTAMPTZ, -- empty until they look for someone again
    CONSTRAINT found_matches_consent_was_given CHECK (consent_ended_at IS NULL OR consented_at IS NOT NULL),
    CONSTRAINT found_matches_consent_needs_ejaab
        CHECK (consented_at IS NULL OR consent_ended_at IS NOT NULL OR met_on_ejaab IS TRUE),
    CONSTRAINT found_matches_no_consent_after_coming_back
        CHECK (came_back_at IS NULL OR consented_at IS NULL OR consent_ended_at IS NOT NULL)
);
-- One match at a time.
CREATE UNIQUE INDEX found_matches_one_open ON found_matches (candidate_id) WHERE came_back_at IS NULL;
CREATE INDEX found_matches_candidate ON found_matches (candidate_id);

-- +goose Down
-- This deletes who found a match, and their consent. Only use it on a test database.
DROP TABLE found_matches;
