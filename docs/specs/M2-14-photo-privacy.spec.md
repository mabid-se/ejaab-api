# M2-14: Photo privacy

Status: approved

## Goal

A candidate chooses who sees the album and each photo, and can blur photos until they accept someone (DEC-013, DEC-086).

## Non-goals

- Applying this when others look at a profile: M4-03 and M4-04.
- The level "Selected users": there is nobody to select before search exists, so it comes with M4-04.

## Acceptance criteria

- **AC-1:** Given Hafsa never chose, then her album is open to verified users, blur is off, and each photo follows the album.
- **AC-2:** Given she sets the album to "Accepted connections" and turns blur on, when she opens her settings, then she sees both.
- **AC-3 (AC-PRV-002):** Given her album is "Accepted connections", when she sets a photo to "Verified users", then it is refused.
- **AC-4:** Given her album is "Verified users", when she sets one photo to "Only me", then only that photo changes.
- **AC-5:** Given a photo has its own level, when she makes the album stricter than that, then the photo follows the album. When she opens the album again, the photo doesn't become more open by itself than she last chose.
- **AC-6:** Given an unknown level, then it is refused and nothing changes.
- **AC-7:** Given Ali uses the ID of Hafsa's photo, then he gets `404`.
- **AC-8:** Given she tightens the album while a photo is opened at the same moment, then the photo never ends up more open than the album.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/privacy` | none | Adds `"photos": { "albumVisibility", "blurUntilAccepted" }` |
| `PUT /api/v1/profile/privacy/photos` | `{ "albumVisibility", "blurUntilAccepted" }` | `204` |
| `PUT /api/v1/profile/photos/{id}/visibility` | `{ "visibility" }`; `null` follows the album | `204` |
| `GET /api/v1/profile/photos` | none | Each photo adds `visibility` |

Levels, from most to least open: `verified_users`, `accepted_connections`, `only_me`.

## Data and transaction behaviour

- Two new columns on `candidates`, one on `photos`.
- The stricter of the photo's own level and the album's level always counts (AC-5). It is worked out by one plain function, which M4 uses too. `visibility` in the answer is the level that counts.
- Both saves lock the candidate row (AC-8).

## Authorization behaviour

Only the candidate, as in M2-11. Representatives get `403`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `visibility`: "A photo can't be more open than your album." |
| AC-6 | `400` | The field: "Please choose one of the options." |
| AC-7 | `404` | "Photo not found." |

Everything else is as in M2-11.

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database; AC-8 sends both together | `internal/profiles` |
| The stricter level counts | The function alone, every combination | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |
