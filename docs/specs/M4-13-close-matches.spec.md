# M4-13: Close matches

Status: implemented

## Goal

A separate list shows people who miss exactly one of the viewer's own Mandatory preferences (FR-MAT-007, DEC-185).

## Non-goals

- Mixing them with the normal recommendations.
- Changing a preference from this list: the app opens the preferences.

## Acceptance criteria

- **AC-1 (AC-MAT-009):** Given Hafsa misses only Ali's Mandatory "lives in Lahore", and Ali passes all of hers, then she is in his Close matches and not in his recommendations.
- **AC-2 (AC-MAT-010):** Given she misses one of his and he fails one of hers, then she is in neither.
- **AC-3:** Given she misses two of his, then she is in neither.
- **AC-4:** Given her score is below the minimum, then she is not in Close matches.
- **AC-5:** Given he may see her city, then the missed item is named: "Hafsa lives in Karachi, not in Lahore."
- **AC-6:** Given he may not see the missed answer, or she didn't answer, then it only says: "One of your Mandatory preferences is not met."
- **AC-7:** Given he has no Mandatory preferences, then the list is empty.
- **AC-8:** Given the night's job, then this list is made in the same way as the recommendations: the same number at most, new people first, exclusions respected, and checked again when opened.

## Affected modules

`internal/matching`, one migration, `openapi.yaml`. No new dependency.

## API contract

`GET /api/v1/close-matches` gives the same answer as `GET /api/v1/recommendations`. Each card also has `"missed": { "field", "text" }`. For AC-6 `field` is `null`.

## Data and transaction behaviour

- `recommendations` gets a column that says which of the two lists a row belongs to. One person can't be in both.
- The setting `daily_recommendations` is the limit for each list.

## Authorization behaviour

As in M4-12. "Not interested" works here too.

## Error behaviour

As in M4-12.

## Observability behaviour

The job also logs how many of these lists were made. Never log a missed preference.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database, after running the job | `internal/matching` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-8 | The endpoint always gave an empty list | pass |
| The counts in the log | No `closeMatches` in the log | pass |

Decided while building:

- The sentence of `missed` is the one from the explanation (M4-09), so it follows the same privacy rules. Only for a country or city, "rather than" becomes ", not in".
- "New people first" counts both lists together: whoever was recommended before is not new in Close matches.
- If the viewer changes a preference during the day, an empty list is made again when it is opened, and a person can then move to the other list. A list that already has people is not filled up until the next day.
- `closeMatches` in the log is how many users got at least one close match.
- Between 00:00 and 05:00 in Pakistan, someone's birthday can already count for the list but not for the shown age. Then the missed age is not named.
