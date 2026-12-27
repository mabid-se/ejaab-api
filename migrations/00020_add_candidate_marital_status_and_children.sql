-- A candidate's marital status and answers about children (M2-06, DEC-024, DEC-025, DEC-043).

-- +goose Up

-- All of them start empty. There is no "married" or "separated" (DEC-043,
-- DEC-044), and nothing about a child is saved except these answers.
ALTER TABLE candidates
    ADD COLUMN marital_status               TEXT CHECK (marital_status IN ('never_married', 'divorced', 'widowed', 'annulled', 'divorce_in_progress')),
    ADD COLUMN has_children                 BOOLEAN,
    ADD COLUMN children_live_with_me        BOOLEAN,
    ADD COLUMN future_children              TEXT CHECK (future_children IN ('want', 'dont_want', 'open')),
    -- Private: never show this answer to another user (DEC-040).
    ADD COLUMN accept_partner_with_children TEXT CHECK (accept_partner_with_children IN ('yes', 'no', 'open')),
    -- IS TRUE also refuses an answer when has_children is empty.
    ADD CONSTRAINT candidates_live_with_me_needs_children CHECK (children_live_with_me IS NULL OR has_children IS TRUE);

-- +goose Down
ALTER TABLE candidates -- dropping a column also drops its rules
    DROP COLUMN marital_status,
    DROP COLUMN has_children,
    DROP COLUMN children_live_with_me,
    DROP COLUMN future_children,
    DROP COLUMN accept_partner_with_children;
