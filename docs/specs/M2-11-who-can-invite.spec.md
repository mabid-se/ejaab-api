# M2-11: Who can send me invitations

Status: implemented

## Goal

A candidate chooses who may invite them: anyone verified, or only people who meet their Mandatory preferences (DEC-053). This slice also starts the privacy settings, which only the candidate can see and change.

## Non-goals

- Using the setting: M5-01 for invitations, M5-12 for phone numbers.

## Acceptance criteria

- **AC-1:** Given Hafsa never chose, when she opens her privacy settings, then the value is "only people who meet my Mandatory preferences".
- **AC-2:** Given she chooses "anyone verified", when she opens them again, then she sees that.
- **AC-3:** Given an unknown value or none, then it is refused and nothing changes.
- **AC-4:** Given a user without a candidate profile opens or changes the settings, then it is refused.
- **AC-5:** Given Ali changes his setting, then Hafsa's does not change.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/privacy` | none | `200` `{ "whoCanInvite" }` |
| `PUT /api/v1/profile/privacy/invitations` | `{ "whoCanInvite" }` | `204` |

`whoCanInvite` is `anyone_verified` or `meets_mandatory`. M2-14 and M2-15 add more to the `GET`.

## Data and transaction behaviour

One new column on `candidates`, with the default `meets_mandatory`.

## Authorization behaviour

Only the candidate, for their own profile. Representatives, with any role, get `403` from M2-17 on.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `whoCanInvite`: "Please choose one of the options." |
| AC-4 | `409` | "There is no profile yet." |
| Not logged in, database down | `401`, `500` | As in every endpoint |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- The privacy settings are only in `GET /api/v1/profile/privacy`, not in `GET /api/v1/profile`, because representatives will read the profile later.
- `openapi.yaml` already shows the whole `Privacy` answer. Until M2-14, M2-15 and M2-25 are built, the API sends only `whoCanInvite`.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-5, and a database problem | `404`: the endpoints did not exist | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
