-- Verify a phone number with WhatsApp (M2-25, DEC-108).

-- +goose Up

-- When the candidate proved that the number is theirs. NULL means not verified.
ALTER TABLE candidates
    ADD COLUMN phone_verified_at TIMESTAMPTZ,
    ADD CONSTRAINT candidates_only_a_number_is_verified CHECK (phone_verified_at IS NULL OR phone_number IS NOT NULL);

-- The codes that candidates send to us in WhatsApp. Each code is for one number.
CREATE TABLE phone_codes (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    phone_number TEXT NOT NULL,
    code_hash    BYTEA NOT NULL UNIQUE, -- scrambled, never the code itself
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at      TIMESTAMPTZ -- also set when a newer code or another number replaced it
);
CREATE INDEX phone_codes_candidate_id ON phone_codes (candidate_id);

-- +goose Down
DROP TABLE phone_codes;
ALTER TABLE candidates
    DROP CONSTRAINT candidates_only_a_number_is_verified,
    DROP COLUMN phone_verified_at;
