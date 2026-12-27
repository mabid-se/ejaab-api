# M2-10: "Prefer not to say" warning

Status: implemented

## Goal

When a candidate chooses "Prefer not to say", the app warns that this may reduce their matches (DEC-070, FR-PRF-006).

## Non-goals

- A separate build session for this slice. The app shows a fixed text when the user picks this answer, so the API needs no new code (owner, 2026-12-27).

## Acceptance criteria

- **AC-1:** Given Hafsa chooses "Prefer not to say" for practice, prayer or sect, then it is saved like any other answer. The API doesn't block it.
- **AC-2:** Given a developer reads `openapi.yaml`, then those three fields say that the app must show the warning, with its text: "This may reduce your matches, because some people need an answer here."
- **AC-3:** Given Ali makes sect Mandatory, then he can't accept "Prefer not to say" as a value (M2-09, AC-5).

## Affected modules

Only the descriptions in `openapi.yaml`, written with the M2 contract. M2-05 tests AC-1, M2-09 tests AC-3, and M2-09 marks this slice as done.

## API contract

No change, only descriptions.

## Data and transaction behaviour

Not applicable: nothing is stored.

## Authorization behaviour

Not applicable: no new endpoint.

## Error behaviour

Not applicable: no new error.

## Observability behaviour

Not applicable: no new code.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 | HTTP with the local database | `internal/profiles`, in M2-05 |
| AC-2 | Read `openapi.yaml` | By hand |
| AC-3 | The preference check | `internal/profiles`, in M2-09 |

Results (2026-12-27): AC-1 passes in M2-05 and AC-3 in M2-09. AC-2: `openapi.yaml` has the warning and its text at the religion section, which holds all three fields.
