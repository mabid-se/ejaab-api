-- The queries that find a change work for a candidate or a representative, as those in
-- verification/identity.sql: the ID of the other one is empty and never matches.

-- name: GetIdentityChange :one
-- The new details that wait, and the names of the ones that differ from the live details.
-- IS DISTINCT FROM also compares empty values, because a surname can be empty.
SELECT sqlc.embed(changes), array_remove(ARRAY[
    CASE WHEN changes.first_name <> coalesce(candidates.first_name, representatives.first_name) THEN 'firstName' END,
    CASE WHEN changes.last_name IS DISTINCT FROM coalesce(candidates.last_name, representatives.last_name) THEN 'lastName' END,
    CASE WHEN changes.gender <> candidates.gender THEN 'gender' END,
    CASE WHEN changes.date_of_birth <> candidates.date_of_birth THEN 'dateOfBirth' END], NULL)::text[] AS fields
FROM identity_changes AS changes
LEFT JOIN candidates ON candidates.id = changes.candidate_id
LEFT JOIN representatives ON representatives.account_id = changes.representative_id
WHERE changes.candidate_id = @candidate_id OR changes.representative_id = @representative_id;

-- name: SaveNameChange :exec
-- Another name replaces the one that waits. A gender or date of birth that waits stays.
INSERT INTO identity_changes (candidate_id, first_name, last_name, gender, date_of_birth)
SELECT candidates.id, @first_name, @last_name, candidates.gender, candidates.date_of_birth FROM candidates WHERE candidates.id = @candidate_id
ON CONFLICT (candidate_id) DO UPDATE SET first_name = excluded.first_name, last_name = excluded.last_name;

-- name: SaveGenderAndBirthChange :exec
-- The same for these two. A name that waits stays.
INSERT INTO identity_changes (candidate_id, first_name, last_name, gender, date_of_birth)
SELECT candidates.id, candidates.first_name, candidates.last_name, @gender, @date_of_birth FROM candidates WHERE candidates.id = @candidate_id
ON CONFLICT (candidate_id) DO UPDATE SET gender = excluded.gender, date_of_birth = excluded.date_of_birth;

-- name: SaveRepresentativeNameChange :exec
INSERT INTO identity_changes (representative_id, first_name, last_name) VALUES ($1, $2, $3)
ON CONFLICT (representative_id) DO UPDATE SET first_name = excluded.first_name, last_name = excluded.last_name;

-- name: DeleteIdentityChange :exec
DELETE FROM identity_changes WHERE candidate_id = @candidate_id OR representative_id = @representative_id;
