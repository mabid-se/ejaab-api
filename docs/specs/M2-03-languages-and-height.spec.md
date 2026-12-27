# M2-03: Languages and height

Status: implemented

## Goal

A candidate adds the languages they speak, with a level, and their height (DEC-093, DEC-094).

## Non-goals

- Saving whether someone prefers feet or centimetres. The app remembers that on the phone; the API always uses centimetres.

## Acceptance criteria

- **AC-1:** Given Hafsa saves Urdu (native), English (fluent) and a height of 163 cm, when she reads her profile, then she sees them.
- **AC-2:** Given she saves the section again with two languages, then the new list replaces the old one.
- **AC-3:** Given the same language twice, more than 10 languages, an unknown level, or an unknown or newly hidden language, then it is refused.
- **AC-4:** Given a height that is not a whole number from 120 to 230, then it is refused.
- **AC-5:** Given Hafsa sends no languages and no height, then both become empty. Both are optional.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

`PUT /api/v1/profile/languages-and-height`, with `{ "languages": [{ "languageId", "level" }], "heightCm" }`. Success: `204`.

`level` is `basic`, `conversational`, `fluent` or `native`. In `GET /api/v1/profile`, `languagesAndHeight` has the same shape, and each language also has its `name`.

## Data and transaction behaviour

New table `candidate_languages`: candidate, option, level. One new column for the height. The list is replaced in one transaction.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `languages`: "Please choose up to 10 different languages, each with a level." |
| AC-4 | `400` | Field `heightCm`: "Please enter a height from 120 to 230 cm." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- Languages come back in the order of the admin's list, not in the order she sent them, because the table has no column for an order.
- A hidden language that she already has stays allowed, as in M2-02.
- A height that is not a number, such as `"tall"`, gets the general `400`: "The request could not be read."

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-5 | The endpoint did not exist (`404`) | pass |
| AC-3 | Wrong languages were saved or gave `500` | pass |
| AC-4 | `163.5` was saved as 163, and other wrong heights gave `500` | pass |
| Only a logged-in candidate | The endpoint did not exist (`404`) | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
