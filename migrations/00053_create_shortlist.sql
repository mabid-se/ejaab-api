-- The people whom a candidate and their representatives saved, in one shared list (M4-14, DEC-046).

-- +goose Up

CREATE TABLE shortlist (
    candidate_id   UUID NOT NULL REFERENCES candidates (id), -- whose list it is
    shortlisted_id UUID NOT NULL REFERENCES candidates (id), -- who is saved
    account_id     UUID NOT NULL REFERENCES accounts (id), -- who added them: the candidate's own, or a representative's
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (candidate_id, shortlisted_id), -- so nobody is in it twice
    CONSTRAINT shortlist_two_people CHECK (candidate_id <> shortlisted_id)
);
CREATE INDEX shortlist_shortlisted ON shortlist (shortlisted_id);
CREATE INDEX shortlist_account ON shortlist (account_id);

-- +goose Down
-- This deletes everybody's shortlist. Only use it on a test database.
DROP TABLE shortlist;
