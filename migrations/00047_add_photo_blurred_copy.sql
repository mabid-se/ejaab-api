-- The blurred copy of a photo, for "Blur until I accept" (M4-03, DEC-086).

-- +goose Up

-- Whether R2 also has the copy: a file with the ID of the photo and "-blurred" as its name.
-- Photos from before this migration have none. Whatever deletes the photo's file must
-- delete the copy too.
ALTER TABLE photos ADD COLUMN has_blurred_copy BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE photos DROP COLUMN has_blurred_copy;
