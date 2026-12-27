# M2-06: Marital status and children

Status: implemented

## Goal

A candidate gives their marital status, says whether they have children, and what they want in future (DEC-043, DEC-024, DEC-025).

## Non-goals

- *Married* and *Separated*, the reason for a divorce, the number of earlier marriages, and documents (DEC-044, DEC-045).
- Names, ages, photos or the number of children.
- Showing the "Divorce in progress" label to others: M4-04.

## Acceptance criteria

- **AC-1:** Given Hafsa answers all questions, when she reads her profile, then she sees her answers. `missing` lists `maritalStatus` until she answers it.
- **AC-2 (AC-PRF-009):** Given someone sends `married` or `separated`, then it is refused.
- **AC-3:** Given Ali has no children, or has not answered, when he sends "children live with me", then it is refused.
- **AC-4:** Given Ali changes "has children" to no, and sends nothing for "live with me", then that answer is empty.
- **AC-5 (AC-PRF-003):** Given a request has a child's name or age, then the API has no field for it, and it is never saved.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

`PUT /api/v1/profile/marital-status-and-children`. Success: `204`. `GET /api/v1/profile` returns `maritalStatusAndChildren` in the same shape.

| Field | Values |
| --- | --- |
| `maritalStatus` | `never_married`, `divorced`, `widowed`, `annulled`, `divorce_in_progress` |
| `hasChildren` | `true`, `false` |
| `childrenLiveWithMe` | `true`, `false`. Only when `hasChildren` is `true` |
| `futureChildren` | `want`, `dont_want`, `open` |
| `acceptPartnerWithChildren` | `yes`, `no`, `open` |

`acceptPartnerWithChildren` is private: other users never see it, whatever the settings (DEC-040).

## Data and transaction behaviour

Five new columns on `candidates`. The database accepts only the values above.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, or another unknown value | `400` | The field: "Please choose one of the options." |
| AC-3 | `400` | Field `childrenLiveWithMe`: "Please first say that you have children." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- Without children, any answer to "live with me" is refused, also `false`. An empty answer is fine.
- Unknown fields, such as a child's name, are ignored and never saved, as in the other sections.
- The database also refuses a "live with me" answer without children.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The endpoint did not exist (`404`), then `missing` did not list marital status | pass |
| AC-2, AC-3 | A wrong answer gave `500` | pass |
| AC-4 | Passed at once: every save replaces the whole section | pass |
| AC-5 | Passed at once: there is no field for it | pass |
| Only a logged-in candidate | Passed at once: every section shares this check | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
