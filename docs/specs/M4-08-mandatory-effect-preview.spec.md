# M4-08: Effect of a Mandatory preference

Status: implemented

## Goal

Before a user makes a preference Mandatory, the app can say in words how many profiles it hides (FR-MAT-005, DEC-185).

## Non-goals

- Exact numbers. Refusing a strict preference: the user decides.
- The effect of the other people's Mandatory preferences.

## Acceptance criteria

- **AC-1:** Given the people whom Ali's other Mandatory preferences leave, when he asks about a new one, then the answer is `few` if it hides less than a quarter of them, `some` up to a half, and `most` above that.
- **AC-2:** Given fewer than 10 people would remain, then `suggestPreferred` is true.
- **AC-3:** Given fewer than 20 people to compare with, then the answer is `unknown` and the app shows nothing. Rough words about a handful of people would be wrong, and could give away someone's hidden answer.
- **AC-4:** Given he asks, then nothing is saved.
- **AC-5:** Given he already has this preference, then the new version is compared, not both.
- **AC-6:** Given a wrong value, an unknown field, or a field that can't be Mandatory, then it is refused as in M2-09.
- **AC-7:** Given any answer, then it has no number and no person.

## Affected modules

`internal/matching`, `internal/profiles`, `openapi.yaml`. No migration and no new dependency.

## API contract

`POST /api/v1/profile/preferences/{field}/effect` with `{ "values", "min", "max" }`, as in M2-09, gives `200` `{ "effect": "few" | "some" | "most" | "unknown", "suggestPreferred": true }`.

The app writes the sentence, such as "This may hide most profiles".

## Data and transaction behaviour

Read only. It compares the discoverable people of the opposite gender who are not excluded (M4-02), with the rules of M4-06.

## Authorization behaviour

As when saving a preference (M2-09): the candidate, or a representative with `edit_profile`. Verification is not needed.

## Error behaviour

As in M2-09, including `409` "Please answer this question about yourself first."

## Observability behaviour

Log the cause of a `500`. Never log a preference.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-7 | HTTP with the local database and 20 or more made-up people | `internal/matching` |
| Real use | Owner, from `ejaab-mobile`. With few test profiles the answer is `unknown` | By hand |

Decided by the owner on 2026-12-30: Hiding under 25% is `few`, up to 50% `some`, more `most`. With fewer than 20 people to compare, the answer is `unknown`.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2 | An empty endpoint: always `unknown` | pass |
| AC-1 (his other Mandatory preferences) | A first version ignored them: `some` instead of `few` | pass |
| AC-3 | The first version said `some` and `most` about fewer than 20 people | pass |
| AC-4, AC-5, AC-6, AC-7 | Passed at once with the first version, which shares its checks with M2-09 | pass |
| Options from the lists | The first version did not read them: always `most` | pass |

Decided while building:

- With `unknown`, `suggestPreferred` is always false. "Few remain" about a handful of people could give away a hidden answer (AC-3).
- The question is always about Mandatory, so a `level` in the request is ignored.
- The limit on Mandatory preferences (M2-12) is not checked here, only when saving.
- Until the basics are saved, the user's own country is the one from sign-up, as elsewhere. This matters for relocation.
