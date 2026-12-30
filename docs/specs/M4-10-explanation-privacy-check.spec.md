# M4-10: Explanation privacy check

Status: implemented

Built together with M4-09.

## Goal

An explanation never gives away a hidden answer or the other person's Mandatory preferences (FR-AI-032).

## Non-goals

- Hiding answers in the profile itself: M4-04.
- Leaving hidden answers out of the matching.

## Acceptance criteria

- **AC-1:** Given Hafsa's sect is "Only me" and Ali prefers Sunni, then the explanation has nothing about sect, whether it matches or not.
- **AC-2:** Given Hafsa didn't answer a question, then there is nothing about it either, so silence doesn't tell Ali that she hides something.
- **AC-3:** Given Hafsa set a field to "Selected users" and selected Ali, then it can be in his explanation.
- **AC-4:** Given Hafsa has Mandatory preferences, then no sentence says so or changes because of them.
- **AC-5 (DEC-040):** Given Ali does not accept a partner with children, then no explanation for Hafsa ever says so.
- **AC-6:** Given Hafsa hides an answer at noon, then Ali's explanation leaves it out from his next request.
- **AC-7:** Given everything that matches is hidden, then the summary is a neutral sentence that doesn't hint at it.
- **AC-8:** Given "first name only", then the surname is never in the text. The text always uses only the first name.

## Affected modules

`internal/matching`. No migration, endpoint or new dependency.

## API contract

Not applicable: it only leaves points out.

## Data and transaction behaviour

It uses the same visibility function as the profile view (M4-04). Hidden points are removed before any text is written, and the summary is chosen from the points that are left.

## Authorization behaviour

What the viewer may see decides, for a representative the same as for the candidate.

## Error behaviour

Not applicable.

## Observability behaviour

Nothing.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1, AC-2, AC-4, AC-5, AC-7, AC-8 | The function alone | `internal/matching` |
| Every field hidden, one by one | One test: the text must not change when the hidden answer changes | `internal/matching` |
| AC-3, AC-6 | HTTP, in M4-12 | `internal/matching` |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-2 | "Prefer not to say" gave a broken sentence | pass |
| Every field hidden, one by one | City, education, field of study, profession and languages were still named | pass |
| Relocation while the residence is hidden | It said where the two live | pass |
| AC-1, AC-4, AC-5, AC-7, AC-8 | An empty function failed them. They passed with the first version, which already used only what the viewer may see | pass |
| AC-3, AC-6 | Over HTTP in M4-12 | not tested yet |

Decided while building:

- "Prefer not to say" is left out like no answer.
- Relocation is left out when the residence is hidden, because the sentence also says something about where that person lives.
- `explain` gets a `person` from `listPeople`, so hidden answers are already empty. M4-12 must not give it anything else.

Decided by the owner on 2026-12-30: Hidden answers are used for matching, but an explanation never mentions them.
