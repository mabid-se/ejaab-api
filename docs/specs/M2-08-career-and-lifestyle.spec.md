# M2-08: Career, timeline, revert and smoking

Status: approved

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
