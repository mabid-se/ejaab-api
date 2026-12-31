-- name: SearchCandidates :one
-- The IDs of one page of people, the newest profile first, and how many there are on all
-- pages. The ID decides between profiles of the same moment, so nobody is on two pages.
-- A filter that is NULL is not used. An empty answer never matches a filter.
WITH found AS (
    SELECT candidates.id, candidates.created_at
    FROM discoverable_candidates JOIN candidates ON candidates.id = discoverable_candidates.id
    WHERE candidates.gender <> @searcher_gender::text
        AND NOT EXISTS (
            SELECT 1 FROM exclusions
            WHERE exclusions.viewer_id = @searcher_id::uuid AND exclusions.candidate_id = candidates.id)
        -- Whoever hides an answer that is filtered on is left out. Every answer that search
        -- offers is visible to verified users until someone chooses another level.
        AND NOT EXISTS (
            SELECT 1 FROM field_visibility AS choices WHERE choices.candidate_id = candidates.id
                AND choices.field = ANY(@filtered::text[]) AND choices.level <> 'verified_users')
        AND (sqlc.narg(min_age)::int IS NULL
            OR date_part('year', age(@today::date::timestamp, candidates.date_of_birth::timestamp)) >= sqlc.narg(min_age)::int)
        AND (sqlc.narg(max_age)::int IS NULL
            OR date_part('year', age(@today::date::timestamp, candidates.date_of_birth::timestamp)) <= sqlc.narg(max_age)::int)
        AND (sqlc.narg(min_height)::int IS NULL OR candidates.height_cm >= sqlc.narg(min_height)::int)
        AND (sqlc.narg(max_height)::int IS NULL OR candidates.height_cm <= sqlc.narg(max_height)::int)
        AND (@marital_statuses::text[] IS NULL OR candidates.marital_status = ANY(@marital_statuses::text[]))
        AND (@sects::text[] IS NULL OR candidates.sect = ANY(@sects::text[]))
        AND (@practices::text[] IS NULL OR candidates.practice = ANY(@practices::text[]))
        AND (@prayers::text[] IS NULL OR candidates.prayer = ANY(@prayers::text[]))
        AND (@hijabs::text[] IS NULL OR candidates.hijab = ANY(@hijabs::text[]))
        AND (@beards::text[] IS NULL OR candidates.beard::text = ANY(@beards::text[]))
        AND (@halal_diets::text[] IS NULL OR candidates.halal_diet = ANY(@halal_diets::text[]))
        AND (@reverts::text[] IS NULL OR candidates.revert::text = ANY(@reverts::text[]))
        AND (@smoking::text[] IS NULL OR candidates.smoking = ANY(@smoking::text[]))
        AND (@countries::text[] IS NULL OR candidates.country = ANY(@countries::text[]))
        AND (@nationalities::text[] IS NULL OR candidates.nationalities && @nationalities::text[]) -- && means: they share one
        -- An option on the first level includes everything under it.
        AND (@cities::text[] IS NULL OR candidates.city_id IN (
            SELECT options.id FROM options
            WHERE options.id = ANY(@cities::text[]::uuid[]) OR options.parent_id = ANY(@cities::text[]::uuid[])))
        AND (@education_levels::text[] IS NULL OR candidates.education_level_id IN (
            SELECT options.id FROM options
            WHERE options.id = ANY(@education_levels::text[]::uuid[]) OR options.parent_id = ANY(@education_levels::text[]::uuid[])))
        AND (@fields_of_study::text[] IS NULL OR candidates.field_of_study_id IN (
            SELECT options.id FROM options
            WHERE options.id = ANY(@fields_of_study::text[]::uuid[]) OR options.parent_id = ANY(@fields_of_study::text[]::uuid[])))
        AND (@professions::text[] IS NULL OR candidates.profession_id IN (
            SELECT options.id FROM options
            WHERE options.id = ANY(@professions::text[]::uuid[]) OR options.parent_id = ANY(@professions::text[]::uuid[])))
        AND (@languages::text[] IS NULL OR EXISTS (
            SELECT 1 FROM candidate_languages AS spoken JOIN options ON options.id = spoken.option_id
            WHERE spoken.candidate_id = candidates.id
                AND (options.id = ANY(@languages::text[]::uuid[]) OR options.parent_id = ANY(@languages::text[]::uuid[]))))
)
SELECT (SELECT count(*) FROM found) AS total,
    ARRAY(SELECT found.id FROM found ORDER BY found.created_at DESC, found.id
        LIMIT @page_size::bigint OFFSET @skip::bigint)::uuid[] AS ids;

-- name: ListPeople :many
-- These people with all their answers, in the same order as the IDs. What the viewer must
-- not see is taken out in Go. Without a viewer, nobody is selected.
SELECT sqlc.embed(candidates), cities.name AS city, professions.name AS profession,
    EXISTS (SELECT 1 FROM selected_users AS selected WHERE selected.candidate_id = candidates.id
        AND selected.selected_id = sqlc.narg(viewer_id)::uuid) AS viewer_is_selected,
    EXISTS (SELECT 1 FROM shortlist WHERE shortlist.candidate_id = sqlc.narg(viewer_id)::uuid
        AND shortlist.shortlisted_id = candidates.id) AS shortlisted,
    -- What there is between the two: an open connection, or a pending invitation. There is at
    -- most one of each, and nobody can invite a connected person (M5-01, M5-04).
    CASE WHEN EXISTS (SELECT 1 FROM connected_candidates AS connected
        WHERE connected.candidate_id = sqlc.narg(viewer_id)::uuid AND connected.other_candidate_id = candidates.id)
    THEN 'connected' ELSE coalesce((SELECT CASE WHEN invitations.recipient_id = candidates.id THEN 'invited' ELSE 'invitation_received' END
        FROM invitations WHERE invitations.status = 'pending'
            AND ((invitations.sender_id = sqlc.narg(viewer_id)::uuid AND invitations.recipient_id = candidates.id)
                OR (invitations.sender_id = candidates.id AND invitations.recipient_id = sqlc.narg(viewer_id)::uuid))
    ), 'none') END::text AS relation
FROM candidates
LEFT JOIN options AS cities ON cities.id = candidates.city_id
LEFT JOIN options AS professions ON professions.id = candidates.profession_id
WHERE candidates.id = ANY(@ids::uuid[])
ORDER BY array_position(@ids::uuid[], candidates.id);

-- name: ListPhotosOf :many
-- All photos of these people, each person's main photo first.
SELECT id, candidate_id, visibility, has_blurred_copy FROM photos
WHERE candidate_id = ANY(@ids::uuid[]) AND removed_at IS NULL ORDER BY candidate_id, position;

-- name: IsViewable :one
SELECT EXISTS (SELECT 1 FROM viewable_candidates WHERE viewer_id = $1 AND candidate_id = $2);

-- name: ListSelectedUsers :one
-- One page of the people on the list of a candidate, the newest first, and how many there
-- are on all pages. Whoever is not available to the candidate now is left out.
WITH shown AS (
    SELECT selected.selected_id, selected.created_at
    FROM selected_users AS selected
    JOIN viewable_candidates AS viewable
        ON viewable.viewer_id = selected.candidate_id AND viewable.candidate_id = selected.selected_id
    WHERE selected.candidate_id = @candidate_id::uuid
)
SELECT (SELECT count(*) FROM shown) AS total,
    ARRAY(SELECT shown.selected_id FROM shown ORDER BY shown.created_at DESC, shown.selected_id
        LIMIT @page_size::bigint OFFSET @skip::bigint)::uuid[] AS ids;

-- name: SelectUser :exec
-- Someone who is already on the list keeps their place.
INSERT INTO selected_users (candidate_id, selected_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: CountOtherSelectedUsers :one
-- How many people are on the list, without this one.
SELECT count(*) FROM selected_users WHERE candidate_id = $1 AND selected_id <> $2;

-- name: UnselectUser :exec
DELETE FROM selected_users WHERE candidate_id = $1 AND selected_id = $2;

-- name: ListOthers :many
-- All answers of everyone whom this candidate could find: discoverable people of the other
-- gender who are not excluded. The answers are for comparing only, also the hidden ones.
SELECT candidates.*
FROM discoverable_candidates JOIN candidates ON candidates.id = discoverable_candidates.id
WHERE candidates.gender <> @viewer_gender::text
    AND NOT EXISTS (
        SELECT 1 FROM exclusions
        WHERE exclusions.viewer_id = @viewer_id::uuid AND exclusions.candidate_id = candidates.id);

-- name: ListOptionsToCompare :many
-- What these people chose from the lists, with the option above it.
SELECT candidates.id AS candidate_id, options.list, options.id, options.parent_id
FROM candidates
-- unnest turns the list of IDs into rows. An empty one finds no option.
CROSS JOIN unnest(ARRAY[candidates.city_id, candidates.education_level_id, candidates.field_of_study_id, candidates.profession_id]
    || ARRAY(SELECT spoken.option_id FROM candidate_languages AS spoken WHERE spoken.candidate_id = candidates.id)) AS chosen(option_id)
JOIN options ON options.id = chosen.option_id
WHERE candidates.id = ANY(@ids::uuid[]);

-- name: ListDiscoverable :many
-- All answers of everyone who can be found, the newest profile first. The ID decides between
-- profiles of the same moment. With IDs, only those people; NULL means everyone.
SELECT candidates.*
FROM discoverable_candidates JOIN candidates ON candidates.id = discoverable_candidates.id
WHERE sqlc.narg(ids)::uuid[] IS NULL OR candidates.id = ANY(sqlc.narg(ids)::uuid[])
ORDER BY candidates.created_at DESC, candidates.id;

-- name: ListPreferencesOf :many
SELECT * FROM preferences WHERE candidate_id = ANY(@ids::uuid[]) ORDER BY candidate_id, field;

-- name: ListExcluded :many
-- Everyone whom this candidate must not be recommended: whoever they can't find, and whoever
-- has a pending invitation from or to them or is connected with them. Search still shows
-- those (M5-01, M5-04).
SELECT candidate_id FROM exclusions WHERE viewer_id = @viewer_id::uuid
UNION -- also removes doubles
SELECT recipient_id FROM invitations WHERE sender_id = @viewer_id::uuid AND status = 'pending'
UNION
SELECT sender_id FROM invitations WHERE recipient_id = @viewer_id::uuid AND status = 'pending'
UNION
SELECT other_candidate_id FROM connected_candidates WHERE candidate_id = @viewer_id::uuid;

-- name: GetPendingInvitation :one
-- The pending invitation between these two people. There is at most one.
SELECT id, sender_id FROM invitations
WHERE status = 'pending' AND ((sender_id = @one_id::uuid AND recipient_id = @other_id::uuid)
    OR (sender_id = @other_id::uuid AND recipient_id = @one_id::uuid));

-- name: IsConnected :one
SELECT EXISTS (SELECT 1 FROM connected_candidates WHERE candidate_id = @one_id::uuid AND other_candidate_id = @other_id::uuid);

-- name: CountInvitationsTo :one
-- How many this candidate sent to one person in the last days. Withdrawn ones count too, but
-- not those that were closed because one of the two found a match.
SELECT count(*) FROM invitations
WHERE sender_id = @sender_id::uuid AND recipient_id = @recipient_id::uuid AND status <> 'closed'
    AND created_at > now() - make_interval(days => @days::int);

-- name: ListChatReaders :many
-- Which kinds of people besides the candidate can read the chats of these candidates now. A
-- wali always can, and another representative with the permission.
SELECT DISTINCT candidate_id, (CASE role WHEN 'wali' THEN role ELSE 'representative' END)::text AS reader
FROM representative_links
WHERE candidate_id = ANY(@ids::uuid[]) AND status = 'active' AND 'read_conversations' = ANY(permissions)
ORDER BY candidate_id, reader DESC; -- the wali first

-- name: LockViewer :exec
-- Makes any other request or job that also locks this candidate wait until this transaction
-- ends, for example one that makes a set. NO KEY lets others still save rows that point to the candidate.
SELECT 1 FROM candidates WHERE id = $1 FOR NO KEY UPDATE;

-- name: ListSet :many
-- One list of one day, the first card first.
SELECT candidate_id FROM recommendations WHERE viewer_id = $1 AND list = $2 AND shown_on = $3 ORDER BY place;

-- name: ListOptionNames :many
SELECT id, name FROM options WHERE id = ANY(@ids::uuid[]);

-- name: ListRecommended :many
-- Everyone who was ever in a list of this candidate, with the last list and day.
SELECT candidate_id, list, shown_on FROM recommendations WHERE viewer_id = $1;

-- name: SaveRecommendations :exec
-- Saves one whole list of one day, in the order of the IDs, or nothing if something fails.
-- Whoever was shown before gets the new list and day.
INSERT INTO recommendations (viewer_id, candidate_id, list, shown_on, place)
SELECT @viewer_id::uuid, chosen.id, @list::text, @day::date, chosen.place
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS chosen(id, place) -- the place counts from 1
ON CONFLICT (viewer_id, candidate_id) DO UPDATE
    SET list = excluded.list, shown_on = excluded.shown_on, place = excluded.place;

-- name: MarkNotInterested :exec
-- Whoever is marked already keeps that mark, with who made it.
INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id) VALUES ($1, $2, 'not_interested', $3)
ON CONFLICT (candidate_id, other_candidate_id, kind) WHERE undone_at IS NULL DO NOTHING;

-- name: UndoNotInterested :exec
UPDATE relationship_events SET undone_at = now()
WHERE candidate_id = $1 AND other_candidate_id = $2 AND kind = 'not_interested' AND undone_at IS NULL;

-- name: ListNotInterested :many
-- One page of the people whom this candidate marked, the newest first. Whoever is not
-- available now is left out. The name is empty when the candidate did it: whoever is not a
-- representative is the candidate. concat_ws leaves out an empty surname.
SELECT events.other_candidate_id, events.created_at,
    concat_ws(' ', representatives.first_name, representatives.last_name)::text AS representative
FROM relationship_events AS events
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = events.candidate_id AND viewable.candidate_id = events.other_candidate_id
LEFT JOIN representatives ON representatives.account_id = events.account_id
WHERE events.candidate_id = @candidate_id::uuid AND events.kind = 'not_interested' AND events.undone_at IS NULL
ORDER BY events.created_at DESC, events.id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountNotInterested :one
SELECT count(*)
FROM relationship_events AS events
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = events.candidate_id AND viewable.candidate_id = events.other_candidate_id
WHERE events.candidate_id = $1 AND events.kind = 'not_interested' AND events.undone_at IS NULL;

-- name: AddToShortlist :exec
-- Whoever is in it already keeps the first date, and who added them.
INSERT INTO shortlist (candidate_id, shortlisted_id, account_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: RemoveFromShortlist :exec
DELETE FROM shortlist WHERE candidate_id = $1 AND shortlisted_id = $2;

-- name: ListShortlist :many
-- One page of the shortlist, the newest first. Whoever is not available now is left out. The
-- name is empty when the candidate added them, as in ListNotInterested.
SELECT shortlist.shortlisted_id, shortlist.created_at,
    concat_ws(' ', representatives.first_name, representatives.last_name)::text AS representative
FROM shortlist
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = shortlist.candidate_id AND viewable.candidate_id = shortlist.shortlisted_id
LEFT JOIN representatives ON representatives.account_id = shortlist.account_id
WHERE shortlist.candidate_id = @candidate_id::uuid
ORDER BY shortlist.created_at DESC, shortlist.shortlisted_id
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountShortlist :one
SELECT count(*)
FROM shortlist
JOIN viewable_candidates AS viewable
    ON viewable.viewer_id = shortlist.candidate_id AND viewable.candidate_id = shortlist.shortlisted_id
WHERE shortlist.candidate_id = $1;
