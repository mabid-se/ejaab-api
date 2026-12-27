# M2-15: Field visibility, first name only, and phone number

Status: implemented

## Goal

A candidate chooses who sees each answer, can hide their surname until they accept someone, and can add a phone number as Private or Open (DEC-088, DEC-089, DEC-175).

## Non-goals

- Applying this when others look: M4-04, and M5-12 for the phone number.
- "Selected users" (M4-04), online status and read receipts (M6), and clear photos on the web (M10).
- Proving that the number is theirs: M2-25.

## Acceptance criteria

- **AC-1:** Given Hafsa never chose, then movement, madhhab and existing children are for accepted connections, and every other field is for verified users.
- **AC-2:** Given she sets "smoking" to "Only me", then only that field changes, and she sees it when she opens her settings.
- **AC-3:** Given a field that has no choice, such as age, name or gender, or an unknown field or level, then it is refused and nothing is saved.
- **AC-4:** Given she turns on "first name only", then it is saved. It is off at first.
- **AC-5:** Given she adds a phone number without choosing Private or Open, then it is refused. The app must not choose for her.
- **AC-6:** Given she adds `+923001234567` as Private, when she opens her settings, then she sees the number, "Private" and "not verified".
- **AC-7:** Given a badly written number, then it is refused.
- **AC-8:** Given she removes the number, then it is no longer stored.
- **AC-9:** Given `acceptPartnerWithChildren`, then it is not in the list of fields, because nobody else ever sees it.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/privacy` | none | Adds `firstNameOnly`, `fields` and `phone` |
| `PUT /api/v1/profile/privacy/fields` | `{ "smoking": "only_me" }`, one or more | `204`. Fields left out don't change |
| `PUT /api/v1/profile/privacy/name` | `{ "firstNameOnly" }` | `204` |
| `PUT /api/v1/profile/phone` | `{ "number", "visibility": "private" }` or `"open"` | `204` |
| `DELETE /api/v1/profile/phone` | none | `204` |

- `phone` is `null` or `{ "number", "visibility", "verified" }`. The number starts with `+` and the country code.
- Levels are those of M2-14.
- Fields: `residence` (country and city together), `existingChildren` (both answers together), `nationalities`, `origin`, `education`, `profession` (with job title), `languages`, `height`, `aboutMe`, `aboutMyFamily`, `lookingFor`, `practice`, `prayer`, `hijab`, `beard`, `halalDiet`, `sect`, `movement`, `madhhab`, `maritalStatus`, `futureChildren`, `familyRole`, `livingArrangement`, `relocation`, `careerPlan`, `partnerCareer`, `marriageTimeline`, `revert`, `smoking`.

## Data and transaction behaviour

New table `field_visibility`: candidate, field, level. Only changed fields have a row; the defaults are in the code. Four new columns on `candidates` for the name choice and the phone.

## Authorization behaviour

Only the candidate, as in M2-11. Representatives get `403`, and never see the phone number here.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | The field: "Please choose one of the options." |
| AC-5 | `400` | Field `visibility`: "Please choose Private or Open." |
| AC-7 | `400` | Field `number`: "Please enter a phone number with its country code, such as +923001234567." |

Everything else is as in M2-11.

## Observability behaviour

Log the cause of a `500`. Never log a phone number.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- There are three new columns on `candidates`, not four. The fourth, when the number was verified, comes with M2-25, as its spec says. Until then `verified` is always `false`. M2-25 must clear it when the number changes.
- An empty list of fields (`{}`) changes nothing and gives `204`.
- A missing `firstNameOnly` is refused, so a surname is never shown by accident.
- A number with spaces or hyphens is refused, as `openapi.yaml` already says. The app removes them first.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The settings had no `fields` | pass |
| AC-2, AC-3, AC-9 | `404`: the endpoint did not exist | pass |
| AC-4 to AC-8 | `404`: the endpoints did not exist | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
