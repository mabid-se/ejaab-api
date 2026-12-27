-- name: GetProfile :one
-- LEFT JOIN also returns a candidate who has not chosen a city yet.
SELECT sqlc.embed(candidates), accounts.country AS sign_up_country, cities.name AS city_name
FROM candidates
JOIN accounts ON accounts.id = candidates.account_id
LEFT JOIN options AS cities ON cities.id = candidates.city_id
WHERE accounts.id = $1 AND accounts.deleted_at IS NULL;

-- name: LockCandidate :one
-- FOR UPDATE makes changes to the same profile wait for each other.
SELECT sqlc.embed(candidates), accounts.country AS sign_up_country
FROM candidates JOIN accounts ON accounts.id = candidates.account_id
WHERE accounts.id = $1 AND accounts.deleted_at IS NULL
FOR UPDATE OF candidates;

-- name: SaveBasics :exec
UPDATE candidates
SET first_name = $2, last_name = $3, nationalities = $4, origin = $5, country = $6, city_id = $7
WHERE id = $1;

-- name: GetListOption :one
-- An option of one list, with the name of its parent, or '' on the first level.
-- Users don't see it when the option or its parent is hidden.
SELECT coalesce(parents.name, '')::text AS parent_name,
    (options.hidden OR coalesce(parents.hidden, false))::boolean AS hidden
FROM options LEFT JOIN options AS parents ON parents.id = options.parent_id
WHERE options.id = $1 AND options.list = $2;

-- name: ListChosenOptions :many
-- The names of the options in a profile. parent_name is '' on the first level.
SELECT options.id, options.name, coalesce(parents.name, '')::text AS parent_name
FROM options LEFT JOIN options AS parents ON parents.id = options.parent_id
WHERE options.id = ANY(@ids::uuid[]);

-- name: SaveEducationAndWork :exec
UPDATE candidates
SET education_level_id = $2, field_of_study_id = $3, profession_id = $4, job_title = $5
WHERE id = $1;
