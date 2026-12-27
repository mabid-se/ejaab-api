# M2-05: Religious practice, sect, movement and madhhab

Status: approved

## Goal

A candidate describes their religious practice and school of thought (DEC-033, DEC-034, DEC-037).

## Non-goals

- "Revert to Islam": M2-08. Who may see these answers: M2-15.
- A separate consent for religious data. The owner decided on 2026-12-27 not to add it now. The lawyer's answer (OQ-012) may add it later.
- A Quran-level field, and an "Ahmadi" option (DEC-033, DEC-035).

## Acceptance criteria

- **AC-1:** Given Hafsa answers all questions, when she reads her profile, then she sees her answers. Only sect is needed to go live, and `missing` lists it until she answers.
- **AC-2:** Given Ali is a man, when he sends a hijab answer, then it is refused. Given Hafsa sends a beard answer, then it is refused.
- **AC-3:** Given Hafsa's sect is Shia, when she sends a Sunni movement, then it is refused. With any sect other than Sunni or Shia, a movement is refused.
- **AC-4:** Given she changes her sect and sends no movement, then the old movement is gone.
- **AC-5:** Given Hafsa corrects her gender (M1-11), then her hijab or beard answer becomes empty.
- **AC-6:** Given an answer that is not in the list below, such as `ahmadi`, then it is refused.

## Affected modules

`internal/profiles`, `internal/accounts` (AC-5), one migration, `openapi.yaml`. No new dependency.

## API contract

`PUT /api/v1/profile/religion`. Success: `204`. `GET /api/v1/profile` returns `religion` in the same shape.

| Field | Values |
| --- | --- |
| `practice` | `very_practising`, `practising`, `moderately_practising`, `not_practising`, `prefer_not_to_say` |
| `prayer` | `always`, `usually`, `sometimes`, `rarely`, `prefer_not_to_say` |
| `hijab` (women) | `hijab`, `niqab`, `neither` |
| `beard` (men) | `true`, `false` |
| `halalDiet` | `strictly_halal`, `mostly`, `not_particular` |
| `sect` | `sunni`, `shia`, `just_muslim`, `other`, `prefer_not_to_say` |
| `movement`, Sunni | `deobandi`, `barelvi`, `ahl_e_hadith_salafi`, `other` |
| `movement`, Shia | `twelver`, `ismaili`, `bohra`, `other` |
| `madhhab` | `hanafi`, `shafii`, `maliki`, `hanbali`, `jafari`, `other` |

"Not specified" is an empty answer (`null`).

## Data and transaction behaviour

Eight new columns on `candidates`. The database accepts only the values above.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-3, AC-6 | `400` | The field: "Please choose one of the options." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer: religion is sensitive data.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-6 | HTTP with the local database | `internal/profiles` |
| AC-5 | HTTP with the local database | `internal/accounts` |
| Real use | Owner, from `ejaab-mobile` | By hand |
