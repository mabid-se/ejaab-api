# M2-07: Family role, living arrangement and relocation

Status: approved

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
