-- The level "Selected users", and who may open whose profile (M4-04, DEC-088).

-- +goose Up

-- The people whom a candidate selected. They see what the candidate set to selected_users.
CREATE TABLE selected_users (
    candidate_id UUID NOT NULL REFERENCES candidates (id), -- whose list it is
    selected_id  UUID NOT NULL REFERENCES candidates (id), -- who is on it
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (candidate_id, selected_id),
    CONSTRAINT selected_users_two_people CHECK (candidate_id <> selected_id)
);
CREATE INDEX selected_users_selected ON selected_users (selected_id);

-- The new level is allowed wherever a candidate chooses one.
ALTER TABLE candidates DROP CONSTRAINT candidates_album_visibility_check,
    ADD CONSTRAINT candidates_album_visibility_check
        CHECK (album_visibility IN ('verified_users', 'accepted_connections', 'selected_users', 'only_me'));
ALTER TABLE photos DROP CONSTRAINT photos_visibility_check,
    ADD CONSTRAINT photos_visibility_check
        CHECK (visibility IN ('verified_users', 'accepted_connections', 'selected_users', 'only_me'));
ALTER TABLE field_visibility DROP CONSTRAINT field_visibility_level_check,
    ADD CONSTRAINT field_visibility_level_check
        CHECK (level IN ('verified_users', 'accepted_connections', 'selected_users', 'only_me'));

-- Who may open whose profile: viewer_id may open candidate_id. "Not interested" doesn't
-- count here: it only keeps someone out of search and recommendations.
CREATE VIEW viewable_candidates AS
SELECT viewers.id AS viewer_id, candidates.id AS candidate_id
FROM discoverable_candidates
JOIN candidates ON candidates.id = discoverable_candidates.id
JOIN candidates AS viewers ON viewers.gender <> candidates.gender
WHERE NOT EXISTS (
    SELECT 1 FROM exclusions
    WHERE exclusions.viewer_id = viewers.id AND exclusions.candidate_id = candidates.id
        AND exclusions.kind <> 'not_interested');

-- +goose Down
-- This deletes everybody's list. What was for selected users becomes "Only me", so nothing
-- is ever more open than its candidate chose.
DROP VIEW viewable_candidates;
UPDATE field_visibility SET level = 'only_me' WHERE level = 'selected_users';
UPDATE photos SET visibility = 'only_me' WHERE visibility = 'selected_users';
UPDATE candidates SET album_visibility = 'only_me' WHERE album_visibility = 'selected_users';
ALTER TABLE field_visibility DROP CONSTRAINT field_visibility_level_check,
    ADD CONSTRAINT field_visibility_level_check
        CHECK (level IN ('verified_users', 'accepted_connections', 'only_me'));
ALTER TABLE photos DROP CONSTRAINT photos_visibility_check,
    ADD CONSTRAINT photos_visibility_check
        CHECK (visibility IN ('verified_users', 'accepted_connections', 'only_me'));
ALTER TABLE candidates DROP CONSTRAINT candidates_album_visibility_check,
    ADD CONSTRAINT candidates_album_visibility_check
        CHECK (album_visibility IN ('verified_users', 'accepted_connections', 'only_me'));
DROP TABLE selected_users;
