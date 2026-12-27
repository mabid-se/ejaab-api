-- name: ListOptions :many
-- The first level comes before the second, so a parent is always read before the
-- options under it.
SELECT * FROM options WHERE list = $1
ORDER BY parent_id IS NOT NULL, position, lower(name);

-- name: LockOption :one
-- An option with the name of its parent, or '' on the first level. FOR UPDATE
-- makes changes to the same option wait for each other, so the audit log always
-- has the right old value.
SELECT sqlc.embed(options), coalesce(parents.name, '')::text AS parent_name
FROM options LEFT JOIN options AS parents ON parents.id = options.parent_id
WHERE options.id = $1
FOR UPDATE OF options;

-- name: GetOption :one
SELECT * FROM options WHERE id = $1;

-- name: ListChildren :many
SELECT * FROM options WHERE parent_id = $1 ORDER BY position, lower(name);

-- name: AddOption :one
INSERT INTO options (list, parent_id, name, position)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ChangeOption :one
UPDATE options SET name = $2, position = $3, hidden = $4 WHERE id = $1
RETURNING *;
