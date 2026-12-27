-- A candidate's family role, living arrangement and relocation (M2-07, DEC-021,
-- DEC-022, DEC-031).

-- +goose Up

-- All of them start empty, and all are optional. Nothing about a visa or
-- immigration status is ever saved (DEC-023).
ALTER TABLE candidates
    ADD COLUMN family_role          TEXT CHECK (family_role IN ('independent', 'family_input', 'joint_decision', 'family_leads')),
    ADD COLUMN living_arrangement   TEXT CHECK (living_arrangement IN ('separate_home', 'with_my_family', 'with_partners_family', 'flexible')),
    ADD COLUMN relocation           TEXT CHECK (relocation IN ('willing', 'partner_must_relocate', 'either', 'open_to_discussing')),
    -- A list of country codes. An empty list means no limit.
    ADD COLUMN relocation_countries TEXT[] NOT NULL DEFAULT '{}' CHECK (cardinality(relocation_countries) <= 20),
    ADD CONSTRAINT candidates_countries_need_relocation CHECK (cardinality(relocation_countries) = 0 OR relocation IS NOT NULL);

-- +goose Down
ALTER TABLE candidates -- dropping a column also drops its rules
    DROP COLUMN family_role,
    DROP COLUMN living_arrangement,
    DROP COLUMN relocation,
    DROP COLUMN relocation_countries;
