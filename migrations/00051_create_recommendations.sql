-- Who was recommended to whom, and when for the last time (M4-11, DEC-100).

-- +goose Up

-- One row for each pair, also after that day, so the job knows who is new to someone and who
-- was shown longest ago. The rows of one viewer with the same day are the set of that day.
CREATE TABLE recommendations (
    viewer_id    UUID NOT NULL REFERENCES candidates (id), -- whose set it is
    candidate_id UUID NOT NULL REFERENCES candidates (id), -- who is recommended
    shown_on     DATE NOT NULL, -- the last day, in Pakistan
    place        INTEGER NOT NULL CHECK (place >= 1), -- 1 is the first card
    PRIMARY KEY (viewer_id, candidate_id),
    -- A place is used once, so a day can't get two sets. It is also the index for reading one.
    UNIQUE (viewer_id, shown_on, place),
    CONSTRAINT recommendations_two_people CHECK (viewer_id <> candidate_id)
);
CREATE INDEX recommendations_candidate ON recommendations (candidate_id);

-- +goose Down
-- This forgets who was recommended, so everyone counts as new again.
DROP TABLE recommendations;
