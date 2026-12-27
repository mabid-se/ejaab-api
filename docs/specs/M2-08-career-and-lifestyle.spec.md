# M2-08: Career, timeline, revert and smoking

Status: implemented

## Goal

A candidate answers the last profile questions: career after marriage, when they want to marry, whether they are a revert, and smoking (DEC-026, DEC-069, DEC-027, DEC-041, DEC-135).

## Non-goals

- Alcohol: never collected (DEC-042).
- Different questions for men and women: both get the same ones.

## Acceptance criteria

- **AC-1:** Given Hafsa answers all five questions, when she reads her profile, then she sees her answers. All are optional.
- **AC-2:** Given Ali and Hafsa both open the career questions, then both may use every answer.
- **AC-3:** Given a value that is not in the list below, then it is refused.
- **AC-4:** Given Hafsa sends nothing for an answer, then it becomes empty.
- **AC-5 (AC-PRF-004, AC-PRF-005):** Given all sections are now built, then no field in `GET /api/v1/profile` or in any `PUT` asks for complexion, caste, alcohol or immigration status.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

`PUT /api/v1/profile/career-and-lifestyle`. Success: `204`. `GET /api/v1/profile` returns `careerAndLifestyle` in the same shape.

| Field | Values |
| --- | --- |
| `careerPlan` | `continue_working`, `flexible`, `plan_to_stop`, `not_working` |
| `partnerCareer` | `continue`, `flexible`, `prefer_not_working`, `no_preference` |
| `marriageTimeline` | `within_6_months`, `6_to_12_months`, `1_to_2_years`, `not_sure` |
| `revert` | `true`, `false` |
| `smoking` | `never`, `occasionally`, `regularly`, `trying_to_quit` |

## Data and transaction behaviour

Five new columns on `candidates`. The database accepts only the values above.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | The field: "Please choose one of the options." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4 | HTTP with the local database | `internal/profiles` |
| AC-5 | Read through `openapi.yaml` | By hand |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- A `revert` that is not `true`, `false` or empty gets the general `400` "The request could not be read.", like the yes/no answers in M2-06.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The endpoint did not exist (`404`) | pass |
| AC-2 | Passed at once with the code for AC-1 | pass |
| AC-3 | A wrong answer gave `500` | pass |
| AC-4 | Passed at once: every save replaces the whole section | pass |
| AC-5 | Searched `openapi.yaml`, the profile code and the migrations: no such field | pass |
| Only a logged-in candidate | Passed at once: every section shares this check | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
