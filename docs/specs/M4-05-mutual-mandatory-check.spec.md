# M4-05: Mutual Mandatory check

Status: implemented

Built after M4-06.

## Goal

One function says whether two candidates pass each other's Mandatory preferences, and if not, which ones fail (DEC-008).

## Non-goals

- Search, which ignores the other person's Mandatory preferences (DEC-053).
- Who can send invitations: M5-01, with this same function.

## Acceptance criteria

- **AC-1:** Given Ali and Hafsa pass each other's Mandatory preferences, then the pair passes.
- **AC-2:** Given only one of them fails the other's, then the pair fails, and the result says whose preference and which field.
- **AC-3 (DEC-039):** Given a Mandatory preference gives "Worth discussing", then it passes. Only a Conflict fails.
- **AC-4:** Given Ali has "never smokes" as Mandatory and Hafsa didn't answer, then she fails it.
- **AC-5 (AC-PRF-001, AC-PRF-013):** Given both chose "Partner must relocate", Ali as Mandatory, and they live in different cities or countries, then the pair fails.
- **AC-6 (AC-PRF-008):** Given Ali accepts only "Never married" or "Divorced" as Mandatory, then a woman with "Divorce in progress" fails.
- **AC-7 (AC-MAT-007):** Given Hafsa wants 25 to 30 as Mandatory, then a man of 45 fails.
- **AC-8:** Given a Preferred preference is a Conflict, then it never makes the pair fail.
- **AC-9:** Given neither has a Mandatory preference, then the pair passes.

## Affected modules

`internal/matching`. No migration, endpoint or new dependency.

## API contract

Not applicable: no endpoint.

## Data and transaction behaviour

A plain function without database access. It gets both candidates' answers and preferences.

## Authorization behaviour

Not applicable: whoever calls it decides what the user sees. The other person's failed fields must never leave the API.

## Error behaviour

Not applicable: it always gives a result.

## Observability behaviour

Nothing. Never log a result.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | The function alone, a table of pairs, each also with the two people swapped | `internal/matching` |

Results (2026-12-30):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-2, AC-4 to AC-7 | An empty function: every pair passed | pass |
| AC-3, AC-8 | With a first version that failed everything not Compatible: both failed | pass |
| AC-1, AC-9 | Passed at once: the empty function passes everyone | pass |

Decided while building: the function is `checkMandatory`. It gives the failed fields of each person apart, and `pass` says whether both lists are empty.

Decided by the owner on 2026-12-30: A Mandatory preference about a question that the other person did not answer fails.
