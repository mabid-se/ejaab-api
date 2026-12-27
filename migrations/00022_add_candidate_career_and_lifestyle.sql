-- A candidate's career plans, marriage timeline, revert and smoking answers
-- (M2-08, DEC-026, DEC-027, DEC-041, DEC-069, DEC-135).

-- +goose Up

-- All of them start empty, and all are optional. Men and women get the same
-- questions. Nothing about alcohol is ever saved (DEC-042).
ALTER TABLE candidates
    ADD COLUMN career_plan       TEXT CHECK (career_plan IN ('continue_working', 'flexible', 'plan_to_stop', 'not_working')),
    ADD COLUMN partner_career    TEXT CHECK (partner_career IN ('continue', 'flexible', 'prefer_not_working', 'no_preference')),
    ADD COLUMN marriage_timeline TEXT CHECK (marriage_timeline IN ('within_6_months', '6_to_12_months', '1_to_2_years', 'not_sure')),
    ADD COLUMN revert            BOOLEAN,
    ADD COLUMN smoking           TEXT CHECK (smoking IN ('never', 'occasionally', 'regularly', 'trying_to_quit'));

-- +goose Down
ALTER TABLE candidates -- dropping a column also drops its rules
    DROP COLUMN career_plan,
    DROP COLUMN partner_career,
    DROP COLUMN marriage_timeline,
    DROP COLUMN revert,
    DROP COLUMN smoking;
