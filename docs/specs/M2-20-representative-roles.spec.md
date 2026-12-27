# M2-20: Representative roles

Status: approved

## Goal

The candidate gives each representative a role and can adjust what it allows. The API checks it on every request (DEC-046, DEC-036).

## Non-goals

- Adding and removing representatives: M2-21.
- Browsing, invitations and chat don't exist yet. Their permissions are saved here and checked in M4, M5 and M6.
- A wali's ID check, and telling the other person about a wali: M3-08, M5-04.

## Acceptance criteria

Farhan is Ali's representative.

- **AC-1:** Given Ali opens his representatives, then he sees each one's name, relationship, role and permissions.
- **AC-2:** Given Ali makes Farhan an Assistant, then Farhan can still read the profile, but his next change is refused.
- **AC-3:** Given Farhan is a Full manager, when Ali switches off "upload photos", then Farhan can edit answers but not photos.
- **AC-4:** Given Ali chooses another role, then the permissions become those of that role, unless he sends his own.
- **AC-5:** Given Farhan is a Wali, then he can only read. Permissions of a Wali can't be adjusted.
- **AC-6:** Given any role, then nobody but Ali can change roles, delete the profile or accept invitations. There is no permission for these.
- **AC-7:** Given Hafsa uses the ID of Ali's representative, then she gets `404`.
- **AC-8:** Given every profile, preference, photo and ID endpoint, then each one checks the right permission.

## Affected modules

`internal/accounts`, `internal/profiles`, `internal/verification`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/representatives` | none | `200` `{ "data": [representative], "meta" }` |
| `PATCH /api/v1/profile/representatives/{id}` | `{ "role", "permissions" }`, one or both | `200` representative |

A representative is `{ "id", "name", "relationship", "role", "permissions" }`. `GET /api/v1/account` also gives Farhan his own `permissions`, so the app can hide buttons.

| Permission | `full_manager` | `assistant` | `wali` |
| --- | --- | --- | --- |
| `edit_profile` (also preferences and ID document) | ✓ | | |
| `upload_photos` (also order and remove) | ✓ | | |
| `browse` | ✓ | ✓ | |
| `shortlist` | ✓ | ✓ | |
| `send_invitations` | ✓ | | |
| `send_messages` | ✓ | | |
| `read_conversations` | ✓ | | ✓ |

Reading the profile is always allowed. `send_messages` needs `read_conversations`.

## Data and transaction behaviour

`representative_links` gets a list of permissions. It is read from the database on every request, so a change counts at once.

## Authorization behaviour

Only the candidate opens and changes representatives. Before the candidate joins, the representative is always a Full manager.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-3, AC-5 (Farhan's change) | `403` | "You do not have permission to do this." |
| AC-5 (Ali adjusts a Wali), unknown permission | `400` | Field `permissions`: "Please choose from the options." |
| Unknown role | `400` | Field `role`: "Please choose a role." |
| AC-6, a representative tries | `403` | "Only the candidate can change this." |
| AC-7 | `404` | "Representative not found." |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-7 | HTTP with the local database | `internal/accounts` |
| AC-8 | HTTP, a table of every endpoint and role | `internal/profiles`, `internal/verification` |
| Real use | Owner, from `ejaab-mobile` | By hand |
