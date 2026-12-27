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

-- name: GetCity :one
-- A city with the code of its country. Users don't see it when the city or its
-- whole country is hidden.
SELECT countries.name AS country, (cities.hidden OR countries.hidden)::boolean AS hidden
FROM options AS cities JOIN options AS countries ON countries.id = cities.parent_id
WHERE cities.id = $1 AND cities.list = 'city';
