-- The person a profile is about, starting with gender and date of birth (S1.3.2).

-- +goose Up
CREATE TABLE candidates (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- UNIQUE allows one candidate per account. It also creates the index.
    account_id    UUID NOT NULL UNIQUE REFERENCES accounts (id),
    gender        TEXT NOT NULL CHECK (gender IN ('male', 'female')),
    date_of_birth DATE NOT NULL, -- only the user themselves may see it, others see an age
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE candidates;
