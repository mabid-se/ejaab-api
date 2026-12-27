# M2-16: Option lists

Status: implemented

## Goal

Super Admins and Admins manage the lists that users choose from, such as professions, without an app release (DEC-122, DEC-092). This is the API part; the screens are in `ejaab-admin`.

## Non-goals

- Lists with fixed answers, such as sect or marital status. Matching rules and safety depend on them, so they stay in the code.
- Deleting an option (it can be hidden), adding a whole new list, and other languages than English (DEC-110).

## Acceptance criteria

Sana is an Admin. Omar is a Moderator. Hafsa is a user.

- **AC-1:** Given a new database, when Hafsa opens a list, then it already has the starting options below.
- **AC-2:** Given Sana adds the role "Data analyst" under "IT", when Hafsa opens the professions, then she sees it there at once.
- **AC-3:** Given Sana renames an option, then everyone who already chose it shows the new name.
- **AC-4:** Given Sana hides an option, then Hafsa no longer sees it, and profiles that already use it keep it. Hiding a first-level option also hides everything under it. Sana can show it again.
- **AC-5:** Given a name is empty, over 80 characters, or already used in the same place, also with other capitals, when Sana saves, then it is refused.
- **AC-6:** Given Sana adds an option under a second-level option, or under an option of another list, or a second level in a one-level list, then it is refused.
- **AC-7:** Given Sana adds, renames, moves, hides or shows an option, then the audit log says who did it, with the old and new value.
- **AC-8:** Given Omar lacks the permission, when he opens or changes lists here, then he gets `403`.

## Affected modules

- New folder `internal/options`: the user endpoint, SQL and tests. `internal/admin`: three handlers and two audit actions, `option_added` and `option_changed`.
- One migration with the table and the starting options. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/option-lists/{list}` (user) | none | `200` `{ "data": [option], "meta" }`, without hidden ones |
| `GET /api/v1/admin/option-lists/{list}` | none | The same, with hidden ones |
| `POST /api/v1/admin/option-lists/{list}/options` | `{ "name", "parentId", "position" }` | `201` option |
| `PATCH /api/v1/admin/options/{id}` | Any of `{ "name", "position", "hidden" }` | `200` option |

An option is `{ "id", "name", "children": [option] }`, and for admins also `position` and `hidden`. All options of a list are on page 1. They are sorted by `position` (a whole number, normally 100), then by name, so "Other" can be last.

| `{list}` | Levels | Starting options, written by the build session |
| --- | --- | --- |
| `education_level` | 1 | Below Matric, Matric / O-Level, Intermediate / A-Level, Diploma, Bachelor's, Master's, MPhil, Doctorate, Islamic studies (Madrasa), Other |
| `field_of_study` | 2 | About 20 fields with their specialisations |
| `profession` | 2 | About 25 industries with their roles, including homemaker, student and not working |
| `language` | 1 | About 40, with all main languages of Pakistan |
| `city` | 2 | First level is a country code (`PK`), second level its cities: about 150 for Pakistan |

## Data and transaction behaviour

New table `options`: ID, list, parent, name, position, hidden. A change and its audit entry are saved in one transaction. The first level of `city` must be a two-letter country code.

## Authorization behaviour

Admin endpoints need `manage_option_lists` (Super Admin, Admin). The user endpoint needs any logged-in user.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-5, empty or too long | `400` | Field `name`: "Please enter a name of up to 80 characters." |
| AC-5, already used | `409` | "This option already exists." |
| AC-6 | `400` | Field `parentId`: "Please choose where this option belongs." |
| Unknown list or option | `404` | "Not found." |
| First level of `city` is not a country code | `400` | Field `name`: "Please enter a two-letter country code, such as PK." |
| `position` is not from 0 to 10000 | `400` | Field `position`: "Please enter a whole number from 0 to 10000." |
| Not logged in, AC-8, database down | `401`, `403`, `500` | As in every admin endpoint |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4 | HTTP with the local database | `internal/options`, `internal/admin` |
| AC-5 to AC-8 | HTTP with the local database | `internal/admin` |
| Real use | Owner, from `ejaab-admin` | By hand |

Decided while building:

- The two messages above for a bad country code and position. The contract already had the limits.
- An unknown `parentId` gets the AC-6 message, not `404`.
- Spaces around a name are removed. A name with a line break or another control character is refused like an empty one.
- An audit entry has the place, such as "profession: IT > Data analyst", and values such as "Data analyst, position 100, shown". Saving without a difference records nothing.
- Homemaker, Student, Retired and Not working are first-level professions with nothing under them.

Results (2026-12-27). "On purpose" means the rule was broken in a temporary copy to prove that the test notices. The admin tests were written together, so they first failed because the endpoints gave `404`:

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | An empty answer | pass |
| AC-2, AC-3, AC-4 | An empty answer for users, `404` for admins | pass |
| AC-5 | `404`. Failed when the index allowed the same first-level name twice on purpose | pass |
| AC-6 | `404`. Failed when each check was removed on purpose | pass |
| AC-7 | `404`. Failed when every save was recorded, and when the lock was removed, on purpose | pass |
| AC-8 | `404`. Failed when the permission was changed on purpose | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-admin` | not yet run |
