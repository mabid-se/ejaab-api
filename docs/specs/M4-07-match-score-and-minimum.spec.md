# M4-07: Match score and minimum

Status: implemented

## Goal

An internal score ranks people, and an admin sets the lowest score that may be recommended (DEC-121).

## Non-goals

- Showing the score to anyone, ever (DEC-009).
- Recommendations themselves: M4-11.

## Acceptance criteria

- **AC-1 (AC-AI-004):** Given Ali has 5 Preferred items, and Hafsa matches 1 and is Worth discussing on 2, then her score is 40. With the minimum 40 she is enough, with 60 she is not.
- **AC-2:** Given a Preferred item that is a Conflict or not answered, then it counts as 0.
- **AC-3:** Given Mandatory items, then they don't count in the score.
- **AC-4:** Given Ali has no Preferred items, then everyone is enough.
- **AC-5:** Given Ali sees Hafsa and Hafsa sees Ali, then each score uses the viewer's own preferences, so they can differ.
- **AC-6:** Given an admin changes the minimum to 60, then it counts for the next set of recommendations, and the change is in the audit log.
- **AC-7:** Given an admin sends something that is not a whole number from 0 to 100, then it is refused.

## Affected modules

`internal/matching`, `internal/settings`, one migration that adds the setting `min_match_score` with the value `40`, `openapi.yaml` (the list of settings). No new dependency.

## API contract

No new endpoint. The setting appears in `GET /api/v1/admin/settings` and is changed as in M1-18.

## Data and transaction behaviour

The score is a plain function, and is never stored. The exact share is compared with the minimum, without rounding.

## Authorization behaviour

The setting needs `manage_settings`, as in M1-18.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `value`: "Please enter a whole number from 0 to 100." |

## Observability behaviour

Never log a score.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | The function alone, a table of examples | `internal/matching` |
| AC-6, AC-7 | HTTP with the local database | `internal/admin` |
| Real use | Owner, from `ejaab-admin` | By hand |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-3, AC-5 | An empty function: everyone reached every minimum | pass |
| AC-4 | Passed at once: the empty function accepts everyone | pass |
| AC-6 | The setting did not exist: `404` | pass |
| AC-7 | With the migration but no check: `200` for `-1`, `101` and empty text | pass |

Decided while building: `scoreFor` gives the score as a fraction, and `reaches` compares it with the minimum. `settings.MinMatchScore` reads the minimum from the database each time. M4-11 is the first to use them, so "the next set of recommendations" (AC-6) is tested there; here the test is that a changed value is read at once.
