# M2-07: Family role, living arrangement and relocation

Status: implemented

## Goal

A candidate says how their family is involved, where the couple would live, and who could move (DEC-031, DEC-021, DEC-022).

## Non-goals

- Comparing two people's answers: M4-06.
- Visa or immigration status: never collected (AC-PRF-004).

## Acceptance criteria

- **AC-1:** Given Hafsa answers all three questions, when she reads her profile, then she sees her answers. All are optional.
- **AC-2:** Given Ali is willing to relocate, when he adds the countries PK and AE, then they are saved. An empty list means no limit.
- **AC-3:** Given countries are sent without a relocation answer, or more than 20, or one twice, or a code that is not a real country, then it is refused.
- **AC-4:** Given a value that is not in the list below, then it is refused.
- **AC-5:** Given Hafsa sends nothing for an answer, then it becomes empty.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

`PUT /api/v1/profile/family-and-relocation`. Success: `204`. `GET /api/v1/profile` returns `familyAndRelocation` in the same shape.

| Field | Values |
| --- | --- |
| `familyRole` | `independent`, `family_input`, `joint_decision`, `family_leads` |
| `livingArrangement` | `separate_home`, `with_my_family`, `with_partners_family`, `flexible` |
| `relocation` | `willing`, `partner_must_relocate`, `either`, `open_to_discussing` |
| `relocationCountries` | List of two-letter codes: where the candidate would move to, or would accept the partner moving from |

## Data and transaction behaviour

Four new columns on `candidates`. The database accepts only the values above.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `relocationCountries`: "Please answer the relocation question and choose up to 20 countries." |
| AC-4 | `400` | The field: "Please choose one of the options." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- Without a relocation answer, an empty list of countries is fine.
- The database also refuses countries without a relocation answer, and more than 20.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The endpoint did not exist (`404`) | pass |
| AC-2 | Passed at once with the code for AC-1 | pass |
| AC-3, AC-4 | A wrong answer was saved or gave `500` | pass |
| AC-5 | Passed at once: every save replaces the whole section | pass |
| Only a logged-in candidate | Passed at once: every section shares this check | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
