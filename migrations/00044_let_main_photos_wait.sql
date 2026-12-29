-- A new main photo of a live profile waits for a moderator (M3-10, DEC-194).

-- +goose Up
ALTER TABLE profile_reviews
    DROP CONSTRAINT profile_reviews_kind_check,
    ADD CONSTRAINT profile_reviews_kind_check CHECK (kind IN ('profile', 'main_photo')),
    ADD COLUMN photo_id UUID REFERENCES photos (id), -- the photo that must be judged
    ADD CONSTRAINT profile_reviews_main_photo_has_a_photo CHECK ((kind = 'main_photo') = (photo_id IS NOT NULL));
CREATE INDEX profile_reviews_photo_id ON profile_reviews (photo_id);
-- Never two photos that wait to be the main one.
CREATE UNIQUE INDEX profile_reviews_one_pending_main_photo ON profile_reviews (candidate_id)
    WHERE status = 'pending' AND kind = 'main_photo';

-- +goose Down
-- This stops with an error if a main photo was sent, so no decision is deleted by accident.
ALTER TABLE profile_reviews
    DROP CONSTRAINT profile_reviews_kind_check,
    ADD CONSTRAINT profile_reviews_kind_check CHECK (kind IN ('profile')),
    DROP COLUMN photo_id; -- also drops its check and index
DROP INDEX profile_reviews_one_pending_main_photo;
