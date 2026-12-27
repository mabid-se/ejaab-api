# M2-12: Limit on Mandatory preferences

Status: implemented

## Goal

A preference starts as Preferred, and a candidate can have at most 5 Mandatory ones. Admins can change the 5 (DEC-185).

## Non-goals

- Telling the user how many profiles a Mandatory preference hides: M4-08.
- Changing existing preferences when an admin lowers the limit.

## Acceptance criteria

- **AC-1:** Given Hafsa saves a preference without a level, then it is Preferred.
- **AC-2 (AC-MAT-008):** Given Ali has 5 Mandatory preferences, when he adds a sixth, then it is refused, he is asked to change one to Preferred first, and nothing changes.
- **AC-3:** Given Ali has 5, when he changes the values of one of those 5, or adds a Preferred one, then it is accepted.
- **AC-4:** Given an admin changes the limit to 7, then Ali can add a sixth at once, and the change is in the audit log.
- **AC-5:** Given an admin lowers the limit to 3, then Ali keeps his 5, but can't add another Mandatory one until he has fewer than 3.
- **AC-6:** Given Ali has 4 and sends two new Mandatory ones at the same moment, then only one is saved.
- **AC-7:** Given an admin sends a limit that is not a whole number from 1 to 20, then it is refused.

## Affected modules

`internal/profiles`, `internal/settings`, one migration that adds the setting `max_mandatory_preferences` with the value `5`, `openapi.yaml`. No new dependency.

## API contract

No new endpoint. In `PUT /api/v1/profile/preferences/{field}`, `level` is now optional. `GET /api/v1/profile/preferences` also returns `maxMandatory`, so the app can show "3 of 5".

## Data and transaction behaviour

The candidate row is locked while counting and saving (AC-6).

## Authorization behaviour

As in M2-01. The setting needs `manage_settings`, as in M1-18.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-5, AC-6 | `409` | "You already have 5 Mandatory preferences. Please change one to Preferred first." (with the real limit) |
| AC-7 | `400` | Field `value`: "Please enter a whole number from 1 to 20." |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6 | HTTP with the local database; AC-6 sends both together | `internal/profiles` |
| AC-4, AC-7 | HTTP with the local database | `internal/admin` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- The message always shows the limit, as agreed. So in AC-5, Ali has 5 but reads "You already have 3 Mandatory preferences".
- A wrong value is reported before the limit, so the user first corrects the preference itself.
- If the setting is missing or badly written, the result is `500`. The API never guesses a limit.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | A missing level was refused | pass |
| AC-2, AC-5 | Another Mandatory preference was accepted | pass |
| AC-3 | Only `maxMandatory` was missing: editing already worked | pass |
| AC-4 | There was no `maxMandatory`, and no limit at 7 | pass |
| AC-6 | Both were saved | pass |
| AC-7 | Every wrong limit was accepted | pass |
| A broken setting is an error | Written after the code | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
