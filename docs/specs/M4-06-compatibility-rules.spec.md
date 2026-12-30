# M4-06: Compatibility rules

Status: approved

## Goal

One function compares a viewer's preference with the other person: Compatible, Worth discussing or Conflict (DEC-039, DEC-184).

## Non-goals

- Whether the pair may be recommended: M4-05. The score: M4-07. The words: M4-09.

## Acceptance criteria

- **AC-1:** Given the tables in `MATCHMAKING_REQUIREMENTS` §8 for living arrangement, relocation, future children, existing children, career, family involvement and marriage timeline, then every cell gives the result in the table.
- **AC-2 (AC-MAT-011):** Given Hafsa chose "Separate home" and Ali "With partner's family", then it is Worth discussing if neither made it Mandatory, and a Conflict if either did.
- **AC-3:** Given both live in the same city, then relocation is always Compatible.
- **AC-4:** Given they live in different countries, and one of them listed relocation countries without the other's country, then relocation is a Conflict. An empty list means no limit.
- **AC-5:** Given any other field, then an answer inside the accepted values or range is Compatible, and outside it is a Conflict.
- **AC-6:** Given several nationalities or languages, then one accepted value is enough. A first-level option includes everything under it.
- **AC-7 (DEC-070):** Given "Prefer not to say", then it is never Compatible.
- **AC-8:** Given the other person didn't answer, then the result is a Conflict, marked as "not answered", so that M4-09 can stay silent about it.
- **AC-9:** Given someone's birthday is today, then the new age counts.

## Affected modules

`internal/matching`. No migration, endpoint or new dependency.

## API contract

Not applicable: no endpoint.

## Data and transaction behaviour

- A plain function without database access.
- Career compares my expectation with the other person's own plan. Existing children compares my answer with whether they have children.
- Marriage timeline: "Not sure" is Worth discussing with everything, also with "Not sure", as the table says.

## Authorization behaviour

Not applicable: it uses hidden answers too. M4-10 makes sure that they are never shown.

## Error behaviour

Not applicable: a field that the code doesn't know is found by a test, not by a user.

## Observability behaviour

Nothing. Never log an answer or a result.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 | The function alone, every cell of every table | `internal/matching` |
| AC-2 to AC-9 | The function alone, a table of examples | `internal/matching` |
| Every preference field of M2-09 has a rule | One test that goes through all of them | `internal/matching` |

Decided by the owner on 2026-12-30: No answer is a Conflict. Hidden answers are used for matching, but never shown.
