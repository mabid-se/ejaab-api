# M4-04: Viewing a profile, and "Selected users"

Status: implemented

## Goal

A verified user opens another profile and sees only what its candidate allows (DEC-088). Candidates also get the level "Selected users".

## Non-goals

- What accepted connections see: M5-04. Phone numbers: M5-12. Reporting a profile: M7.
- "Who viewed my profile" (RM-001).

## Acceptance criteria

- **AC-1 (AC-PRF-007):** Given Hafsa never changed her settings, when Ali opens her profile, then he sees her answers, but not her movement, madhhab or existing children.
- **AC-2:** Given she set "smoking" to "Only me", then he gets `null`. An unanswered field is `null` too, so Ali can't tell the difference.
- **AC-3 (AC-PRV-003):** Given "first name only", then her surname is left out.
- **AC-4:** Given any profile, then Ali sees her age, but never her date of birth, phone number, preferences, or whether she accepts a partner with children.
- **AC-5:** Given photos with different levels, then he gets only those that he may see, in her order, blurred if she chose that.
- **AC-6 (FR-PRV-030):** Given Hafsa excluded him (M4-02), hid or deleted her profile, is not approved, is a man, or never existed, then Ali always gets exactly the same answer.
- **AC-7:** Given Ali himself marked her as "Not interested", then he can still open her profile.
- **AC-8:** Given Hafsa sets "smoking" to "Selected users" and selects Ali, then he sees it and Bilal doesn't. She has one list of people for all her fields and photos. Nobody is told that they are on it.
- **AC-9:** Given her album is "Selected users", then a photo can't be "Accepted connections". A selected user sees a photo only if both levels allow it, and still blurred if blur is on.
- **AC-10:** Given she removes Ali from her list, then it counts from his next request.

## Affected modules

`internal/matching`, `internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `GET /api/v1/candidates/{id}` | `200` the profile |
| `GET /api/v1/profile/selected-users` | `200` `{ "data": [card], "meta" }`, 20 to a page |
| `PUT /api/v1/profile/selected-users/{id}` | `204`, also if already selected |
| `DELETE /api/v1/profile/selected-users/{id}` | `204`, also if not selected |

- The profile has `id`, names, `age`, the sections of `GET /api/v1/profile` where hidden answers are `null` (also names), and `photos` as `[{ "url", "blurred" }]`.
- New level `selected_users`, between `accepted_connections` and `only_me`, in every setting of M2-14 and M2-15.

## Data and transaction behaviour

- New table `selected_users`: candidate, selected candidate, when. At most 100 people.
- The three level lists in the database get the new level.
- One plain function decides what a viewer may see. Cards, profiles and explanations all use it.
- Someone on the list who is no longer available is not shown in it.

## Authorization behaviour

Viewing: verified, and `browse` for a representative. The list: only the candidate, as with the other privacy settings.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-6, also when selecting | `404` | "This profile is no longer available to you." |
| Not verified | `403` | As in M3-12 |
| 100 people selected | `409` | "You can select up to 100 people. Please remove one first." |
| Photo storage does not answer | `503` | As in M2-13 |

## Observability behaviour

Log the cause of a `500`. Never log who viewed whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP with the local database | `internal/matching` |
| Every field, every level | HTTP, a table | `internal/matching` |
| New level in the settings | HTTP | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-30):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-8, AC-10 | The endpoints only existed as empty stubs | pass |
| Every field, every level | The same | pass |
| AC-9, new level in the settings | `400`: the level did not exist | pass |
| Migration | Up, down and up again, by the test in `internal/testdb`. Going down with data was tried once: "Selected users" becomes "Only me" | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |

Decided while building:

- Search filters did not change: a filter finds only people who show that answer to all verified users (M4-01). So a selected user sees the answer on the card and profile, but can't filter on it.
- A viewer who is no longer verified gets nothing that is for selected users, also not on the blurred cards.
- People on the list who are not available now still count towards the 100, because they can come back.
- Who may open whose profile is one view, `viewable_candidates`, for the rest of M4. What they see is decided by `profiles.MaySee`.
- `shortlisted` is in the contract, but comes with M4-14.

Decided by the owner on 2026-12-30: One list of selected people for all fields and photos, at most 100.
