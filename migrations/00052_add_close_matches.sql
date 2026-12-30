-- A second list for each day: the close matches (M4-13, DEC-185).

-- +goose Up

-- Each pair still has one row, so nobody is in both lists of a viewer. All rows from before
-- are recommendations.
ALTER TABLE recommendations
    ADD COLUMN list TEXT NOT NULL DEFAULT 'recommended' CHECK (list IN ('recommended', 'close')),
    DROP CONSTRAINT recommendations_viewer_id_shown_on_place_key,
    -- Each list counts its own places from 1.
    ADD CONSTRAINT recommendations_place_key UNIQUE (viewer_id, list, shown_on, place);
-- From now on, whoever saves a row must say which list it is.
ALTER TABLE recommendations ALTER COLUMN list DROP DEFAULT;

-- +goose Down
-- This forgets the close matches, because both lists use the same places.
DELETE FROM recommendations WHERE list = 'close';
ALTER TABLE recommendations
    DROP CONSTRAINT recommendations_place_key,
    DROP COLUMN list,
    ADD CONSTRAINT recommendations_viewer_id_shown_on_place_key UNIQUE (viewer_id, shown_on, place);
