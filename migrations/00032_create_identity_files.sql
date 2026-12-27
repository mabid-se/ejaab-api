-- Which ID document and selfie a candidate has sent (M2-18, DEC-096, DEC-097). The
-- images are in their own private bucket in Cloudflare R2, apart from the photos.

-- +goose Up
CREATE TABLE identity_files (
    candidate_id     UUID PRIMARY KEY REFERENCES candidates (id),
    document_type    TEXT CHECK (document_type IN ('passport', 'national_id', 'driving_licence')),
    document_country TEXT,
    -- The names of the files in R2. Empty until the image is sent.
    front_file       UUID,
    back_file        UUID,
    selfie_file      UUID,
    -- When images were sent in the last 24 hours, to limit how many.
    sent_at          TIMESTAMPTZ[] NOT NULL DEFAULT '{}',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT identity_files_type_has_a_country CHECK ((document_type IS NULL) = (document_country IS NULL)),
    CONSTRAINT identity_files_images_have_a_document
        CHECK (document_type IS NOT NULL OR (front_file IS NULL AND back_file IS NULL)),
    CONSTRAINT identity_files_passport_has_no_back CHECK (document_type <> 'passport' OR back_file IS NULL)
);

-- +goose Down
DROP TABLE identity_files;
