-- name: GetProfile :one
-- The profile of a candidate, or the one that a representative manages. LockCandidate
-- finds it in the same way. LEFT JOIN also returns a draft, which has no owner yet, and
-- a candidate who has not chosen a city yet.
SELECT sqlc.embed(candidates), owners.country AS sign_up_country, cities.name AS city_name,
    EXISTS (SELECT 1 FROM photos WHERE candidate_id = candidates.id AND removed_at IS NULL) AS has_photo,
    EXISTS (SELECT 1 FROM consents WHERE candidate_id = candidates.id) AS agreed,
    EXISTS (SELECT 1 FROM identity_files WHERE candidate_id = candidates.id AND selfie_file IS NOT NULL) AS has_selfie
FROM accounts AS users
LEFT JOIN representative_links AS links ON links.account_id = users.id AND links.status = 'active'
JOIN candidates ON candidates.account_id = users.id OR candidates.id = links.candidate_id
LEFT JOIN accounts AS owners ON owners.id = candidates.account_id
LEFT JOIN options AS cities ON cities.id = candidates.city_id
WHERE users.id = $1 AND users.deleted_at IS NULL AND candidates.deleted_at IS NULL;

-- name: LockCandidate :one
-- FOR UPDATE makes changes to the same profile wait for each other.
SELECT sqlc.embed(candidates), owners.country AS sign_up_country
FROM accounts AS users
LEFT JOIN representative_links AS links ON links.account_id = users.id AND links.status = 'active'
JOIN candidates ON candidates.account_id = users.id OR candidates.id = links.candidate_id
LEFT JOIN accounts AS owners ON owners.id = candidates.account_id
WHERE users.id = $1 AND users.deleted_at IS NULL AND candidates.deleted_at IS NULL
FOR UPDATE OF candidates;

-- name: GetPermissions :one
-- What a representative may do with this profile now. Without a row, they have no access.
SELECT permissions FROM representative_links WHERE candidate_id = $1 AND account_id = $2 AND status = 'active';

-- name: SaveBasics :exec
UPDATE candidates
SET nationalities = $2, origin = $3, country = $4, city_id = $5
WHERE id = $1;

-- name: SaveName :exec
UPDATE candidates SET first_name = @first_name::text, last_name = @last_name WHERE id = @id;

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

-- name: ListCandidateLanguages :many
-- In the same order as the list that users choose from.
SELECT options.id, options.name, candidate_languages.level
FROM candidate_languages JOIN options ON options.id = candidate_languages.option_id
WHERE candidate_languages.candidate_id = $1
ORDER BY options.position, lower(options.name);

-- name: SaveHeight :exec
UPDATE candidates SET height_cm = $2 WHERE id = $1;

-- name: DeleteCandidateLanguages :exec
DELETE FROM candidate_languages WHERE candidate_id = $1;

-- name: AddCandidateLanguage :exec
INSERT INTO candidate_languages (candidate_id, option_id, level) VALUES ($1, $2, $3);

-- name: SaveTexts :exec
UPDATE candidates SET about_me = $2, about_my_family = $3, looking_for = $4 WHERE id = $1;

-- name: SaveReligion :exec
UPDATE candidates
SET practice = $2, prayer = $3, hijab = $4, beard = $5, halal_diet = $6, sect = $7, movement = $8, madhhab = $9
WHERE id = $1;

-- name: SaveMaritalStatusAndChildren :exec
UPDATE candidates
SET marital_status = $2, has_children = $3, children_live_with_me = $4, future_children = $5,
    accept_partner_with_children = $6
WHERE id = $1;

-- name: SaveFamilyAndRelocation :exec
UPDATE candidates
SET family_role = $2, living_arrangement = $3, relocation = $4, relocation_countries = $5
WHERE id = $1;

-- name: SaveCareerAndLifestyle :exec
UPDATE candidates
SET career_plan = $2, partner_career = $3, marriage_timeline = $4, revert = $5, smoking = $6
WHERE id = $1;

-- name: ListPreferences :many
SELECT * FROM preferences WHERE candidate_id = $1 ORDER BY field;

-- name: SavePreference :exec
-- If there already is a preference for this field, the new one replaces it.
INSERT INTO preferences (candidate_id, field, level, accepted_values, minimum, maximum)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (candidate_id, field) DO UPDATE
SET level = excluded.level, accepted_values = excluded.accepted_values,
    minimum = excluded.minimum, maximum = excluded.maximum;

-- name: DeletePreferences :exec
DELETE FROM preferences WHERE candidate_id = $1 AND field = ANY(@fields::text[]);

-- name: SaveWhoCanInvite :exec
UPDATE candidates SET who_can_invite = $2 WHERE id = $1;

-- name: SavePhotoPrivacy :exec
UPDATE candidates SET album_visibility = $2, blur_until_accepted = $3 WHERE id = $1;

-- name: ListFieldVisibility :many
-- The levels that these candidates chose. A field without a row has its default.
SELECT candidate_id, field, level FROM field_visibility WHERE candidate_id = ANY(@ids::uuid[]);

-- name: SaveFieldVisibility :exec
-- unnest turns the two lists into rows: the first field with the first level, and so on.
INSERT INTO field_visibility (candidate_id, field, level)
SELECT @candidate_id, unnest(@fields::text[]), unnest(@levels::text[])
ON CONFLICT (candidate_id, field) DO UPDATE SET level = excluded.level;

-- name: SaveNamePrivacy :exec
UPDATE candidates SET first_name_only = $2 WHERE id = $1;

-- name: SaveChatPrivacy :exec
UPDATE candidates SET read_receipts = $2, online_status = $3 WHERE id = $1;

-- name: SaveProfileVisibility :exec
UPDATE candidates SET profile_visibility = $2 WHERE id = $1;

-- name: SaveFoundMatch :exec
-- Saves a new match, or changes the answers of the one that counts. The time of a consent
-- stays when the same answer is sent again.
INSERT INTO found_matches (candidate_id, met_on_ejaab, consented_at)
VALUES (@candidate_id, @met_on_ejaab, CASE WHEN @story_consent::boolean THEN now() END)
ON CONFLICT (candidate_id) WHERE came_back_at IS NULL DO UPDATE SET met_on_ejaab = excluded.met_on_ejaab,
    consented_at = CASE WHEN @story_consent::boolean AND (found_matches.consented_at IS NULL OR found_matches.consent_ended_at IS NOT NULL)
        THEN now() ELSE found_matches.consented_at END,
    consent_ended_at = CASE WHEN NOT @story_consent::boolean AND found_matches.consented_at IS NOT NULL
        THEN coalesce(found_matches.consent_ended_at, now()) END;

-- name: GetFoundMatch :one
SELECT met_on_ejaab, (consented_at IS NOT NULL AND consent_ended_at IS NULL)::boolean AS story_consent
FROM found_matches WHERE candidate_id = $1 AND came_back_at IS NULL;

-- name: EndFoundMatch :exec
-- The candidate looks for someone again, so a consent ends too. Does nothing without a match.
UPDATE found_matches SET came_back_at = now(),
    consent_ended_at = CASE WHEN consented_at IS NOT NULL THEN coalesce(consent_ended_at, now()) END
WHERE candidate_id = $1 AND came_back_at IS NULL;

-- name: SavePhone :exec
-- The same number stays verified. A new one, or none, is not verified.
UPDATE candidates
SET phone_number = $2, phone_visibility = $3,
    phone_verified_at = CASE WHEN phone_number = $2 THEN phone_verified_at END
WHERE id = $1;

-- name: CancelPhoneCodes :exec
UPDATE phone_codes SET used_at = now() WHERE candidate_id = $1 AND used_at IS NULL;

-- name: DeleteOldPhoneCodes :exec
DELETE FROM phone_codes WHERE candidate_id = $1 AND created_at <= now() - interval '24 hours';

-- name: CountPhoneCodes :one
SELECT count(*) FROM phone_codes WHERE candidate_id = $1;

-- name: StartPhoneCode :one
-- Returns when the code stops working. VerifyPhone has the same 30 minutes.
INSERT INTO phone_codes (candidate_id, phone_number, code_hash) VALUES ($1, $2, $3)
RETURNING (created_at + interval '30 minutes')::timestamptz AS expires_at;

-- name: ListPhotos :many
-- The main photo is first. Another one may wait to become it (M3-10).
SELECT id, visibility, EXISTS (
    SELECT 1 FROM profile_reviews AS reviews
    WHERE reviews.photo_id = photos.id AND reviews.kind = 'main_photo' AND reviews.status = 'pending') AS waiting_as_main
FROM photos WHERE photos.candidate_id = $1 AND removed_at IS NULL ORDER BY position;

-- name: CountNewPhotos :one
-- Removed photos count too, so nobody can add and remove photos without end.
SELECT count(*) FROM photos WHERE candidate_id = $1 AND created_at > now() - interval '24 hours';

-- name: AddPhoto :exec
-- The new photo becomes the last one. Its blurred copy is already stored.
INSERT INTO photos (id, candidate_id, position, has_blurred_copy)
SELECT $1, $2, coalesce(max(position), 0) + 1, true FROM photos WHERE candidate_id = $2 AND removed_at IS NULL;

-- name: OrderPhotos :exec
-- Each photo gets the place that its ID has in the list.
UPDATE photos SET position = array_position(@ids::uuid[], id) WHERE candidate_id = $1 AND removed_at IS NULL;

-- name: AskForMainPhoto :exec
INSERT INTO profile_reviews (candidate_id, kind, photo_id) VALUES ($1, 'main_photo', $2);

-- name: CancelMainPhoto :exec
-- Ends the request for a photo, if there is one that a moderator has not decided yet.
DELETE FROM profile_reviews WHERE candidate_id = $1 AND photo_id = $2 AND kind = 'main_photo' AND status = 'pending';

-- name: SavePhotoVisibility :execrows
UPDATE photos SET visibility = $3 WHERE id = $1 AND candidate_id = $2 AND removed_at IS NULL;

-- name: RemovePhoto :execrows
UPDATE photos SET removed_at = now() WHERE id = $1 AND candidate_id = $2 AND removed_at IS NULL;
