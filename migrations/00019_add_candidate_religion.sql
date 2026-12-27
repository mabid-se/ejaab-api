-- A candidate's religious practice, sect, movement and madhhab (M2-05, DEC-033, DEC-034, DEC-037).

-- +goose Up

-- All of them can stay empty, which means "Not specified". This is sensitive
-- data: never write it to a log.
ALTER TABLE candidates
    ADD COLUMN practice   TEXT CHECK (practice IN ('very_practising', 'practising', 'moderately_practising', 'not_practising', 'prefer_not_to_say')),
    ADD COLUMN prayer     TEXT CHECK (prayer IN ('always', 'usually', 'sometimes', 'rarely', 'prefer_not_to_say')),
    ADD COLUMN hijab      TEXT CHECK (hijab IN ('hijab', 'niqab', 'neither')),
    ADD COLUMN beard      BOOLEAN,
    ADD COLUMN halal_diet TEXT CHECK (halal_diet IN ('strictly_halal', 'mostly', 'not_particular')),
    ADD COLUMN sect       TEXT CHECK (sect IN ('sunni', 'shia', 'just_muslim', 'other', 'prefer_not_to_say')),
    ADD COLUMN movement   TEXT,
    ADD COLUMN madhhab    TEXT CHECK (madhhab IN ('hanafi', 'shafii', 'maliki', 'hanbali', 'jafari', 'other')),
    ADD CONSTRAINT candidates_hijab_only_women CHECK (hijab IS NULL OR gender = 'female'),
    ADD CONSTRAINT candidates_beard_only_men CHECK (beard IS NULL OR gender = 'male'),
    -- IS TRUE also refuses a movement without a sect. A CHECK accepts an unknown
    -- result, and comparing with an empty sect gives one.
    ADD CONSTRAINT candidates_movement_fits_sect CHECK ((
        movement IS NULL
        OR (sect = 'sunni' AND movement IN ('deobandi', 'barelvi', 'ahl_e_hadith_salafi', 'other'))
        OR (sect = 'shia' AND movement IN ('twelver', 'ismaili', 'bohra', 'other'))
    ) IS TRUE);

-- +goose Down
ALTER TABLE candidates -- dropping a column also drops its rules
    DROP COLUMN practice,
    DROP COLUMN prayer,
    DROP COLUMN hijab,
    DROP COLUMN beard,
    DROP COLUMN halal_diet,
    DROP COLUMN sect,
    DROP COLUMN movement,
    DROP COLUMN madhhab;
