# M3-09: Re-verification warning

Status: implemented

## Goal

Before a change that must be checked again, the user is warned, and it is saved only if they confirm (DEC-098, FR-IDV-032).

## Non-goals

- What happens after confirming: M3-10. Both are built in one session, because a warning alone would do nothing.

## Acceptance criteria

- **AC-1 (AC-IDV-004):** Given Ali is verified, when he changes his date of birth without confirming, then nothing is saved and the app is told to show the warning. When he confirms, the change is accepted (M3-10).
- **AC-2:** Given he changes his name or gender, or chooses another main photo, then the same happens.
- **AC-3 (AC-IDV-005):** Given he changes only his city, then there is no warning.
- **AC-4:** Given he changes his name and city together without confirming, then neither is saved.
- **AC-5:** Given he was never verified, then a change of name, gender or date of birth gives no warning. The main photo gives none until the profile is approved.
- **AC-6:** Given his ID document has expired (M3-11), then the warnings are the same as for a verified person. (M3-11 is built later and tests this.)
- **AC-7:** Given Farhan is a verified representative, when he changes his own name, then he gets the warning too.
- **AC-8:** Given Ali sends the name he already has, then there is no warning.

## Affected modules

`internal/profiles`, `internal/accounts`, `openapi.yaml`. No migration and no new dependency.

## API contract

These get an optional `confirmed` (true or false) in the request: `PUT /api/v1/profile/basics`, `PUT /api/v1/account/candidate`, `PUT /api/v1/representative` and `PUT /api/v1/profile/photos/order`.

Without it, the answer is `409` with one entry in `errors`: the field `confirmed`. The app knows from this field that it must ask, not show an error. `openapi.yaml` says so.

## Data and transaction behaviour

Nothing is stored for the warning.

## Authorization behaviour

As before for each endpoint. A Full manager can confirm a change of the name or main photo, and the candidate is notified as usual.

## Error behaviour

| Case | Status | Message in `confirmed` |
| --- | --- | --- |
| Name, gender or date of birth | `409` | "Changing this requires identity verification again." |
| Main photo | `409` | "We check a new main photo first. Until then, your current one stays." |

## Observability behaviour

Nothing new.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database | `internal/profiles`, `internal/accounts` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- A wrong answer, such as a city that is not in the list, is told before the warning.
- While an officer is checking, the answer is "We are checking your identity.", without a warning.
- A name or photo that already waits was confirmed before, so sending it again gives no warning.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-4, AC-6, AC-7 | The change was saved without a question (204) | pass |
| AC-3, AC-5, AC-8 | Passed in the same tests | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
