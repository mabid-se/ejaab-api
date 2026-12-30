# M4-03: Blurred cards and blurred photos

Status: implemented

## Goal

Unverified users see only cards with age, city and profession (DEC-054, DEC-179). Verified users see a really blurred copy when a candidate chose "Blur until I accept" (DEC-086).

## Non-goals

- Showing the clear photo after accepting: M5-04.
- The look of the card: `ejaab-mobile`.

## Acceptance criteria

- **AC-1 (AC-MAT-003):** Given Ali is not verified, when he searches, then each card has only age, city and profession: no name, photo or ID.
- **AC-2 (AC-ROL-011):** Given Ali is verified but Farhan is not, when Farhan searches for him, then he gets the same cards as in AC-1. So does a verified Farhan while Ali is not verified.
- **AC-3:** Given Hafsa's city or profession is not for all verified users, then it is empty on these cards too.
- **AC-4:** Given Ali is not verified, when he filters on age, country, city or profession, then it works. Any other filter is refused, because it would tell him more than the card.
- **AC-5:** Given Ali becomes verified, then his next search has normal cards.
- **AC-6 (AC-PRV-001):** Given Hafsa turned blur on, when verified Ali finds her, then he gets a link to a blurred copy. Nothing in the answer leads to the clear photo.
- **AC-7:** Given she turns blur off, then he gets the clear photo.
- **AC-8:** Given a new photo is uploaded, then its blurred copy is made at once. If either file can't be stored, the photo is not added.
- **AC-9:** Given an old photo without a blurred copy, then others get no photo while blur is on.

## Affected modules

`internal/matching`, `internal/profiles` (photo upload), one migration, `openapi.yaml`. No new dependency: Go can make a picture small by itself.

## API contract

`POST /api/v1/search` now also answers unverified users, with `"blurred": true` and cards of `{ "age", "city", "profession" }`. For verified users `blurred` is `false`.

`photo.blurred` on a normal card says that the link leads to the blurred copy.

## Data and transaction behaviour

- The blurred copy is a tiny JPEG, 16 pixels wide. The app shows it large, so it looks blurred, and no detail can be brought back.
- It is a second file in the photo bucket. A new column on `photos` says whether it exists. Whatever deletes the photo file also deletes the copy.
- Only test photos exist today, so old ones are not converted: upload them again.

## Authorization behaviour

Anyone logged in with a candidate profile, or a representative with `browse`. The API decides which card they get, never the app.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-4 | `403` | As in M3-12 |
| AC-8 | `503` | As in M2-13 |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-7, AC-9 | HTTP with the local database and a fake R2 | `internal/matching` |
| AC-8 | HTTP with a fake R2 that fails | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-30):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-5 | The answer had no `blurred`, and unverified users were refused | pass |
| AC-6, AC-7, AC-9 | No photo while blur was on, also with a copy | pass |
| AC-8 | Only one file was stored, and a failed copy was not noticed | pass |
| Migration | Up, down and up again, by the test in `internal/testdb` | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |

Decided while building:

- The copy is named after the photo, with `-blurred` behind it. The link is signed for that one file, so changing the name in it doesn't open the clear photo.
- Each pixel of the copy is the average of a whole part of the photo.
- If blur is on and only some photos have a copy, the card shows the first one that has it.

Decided by the owner on 2026-12-30: Unverified users can only filter on age, country, city and profession.
