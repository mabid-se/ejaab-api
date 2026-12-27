-- The one-time link with which a candidate agrees to the profile that a
-- representative made for them, and the record of that (M2-19, DEC-048, DEC-108).

-- +goose Up
CREATE TABLE links (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind         TEXT NOT NULL CHECK (kind IN ('consent')), -- M2-21 adds another kind
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    token_hash   BYTEA NOT NULL UNIQUE, -- scrambled, never the token itself
    -- The moment of the insert, as in audit_log. It decides which link is the newest.
    created_at   TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ -- when it was answered, or replaced by a newer link
);
CREATE INDEX links_candidate_id ON links (candidate_id);

-- Who agreed, to whom, to which text and when. The API only adds and reads rows.
CREATE TABLE consents (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id      UUID NOT NULL REFERENCES candidates (id),
    account_id        UUID NOT NULL REFERENCES accounts (id), -- who agreed
    representative_id UUID NOT NULL REFERENCES representatives (account_id),
    relationship      TEXT NOT NULL,
    consent_text      TEXT NOT NULL, -- with the representative's name at that moment
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX consents_candidate_id ON consents (candidate_id);
CREATE INDEX consents_account_id ON consents (account_id);
CREATE INDEX consents_representative_id ON consents (representative_id);

-- +goose Down
DROP TABLE consents;
DROP TABLE links;
