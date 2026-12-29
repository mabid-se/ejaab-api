# M3-08: Representative ID verification

Status: implemented

## Goal

A representative proves their own identity, which they need before invitations, chat and full profiles (DEC-049, DEC-179).

## Non-goals

- Blocking those things: M3-12 and later milestones.
- Proof of the relationship: it is self-declared (DEC-099).
- Asking for a date of birth. The officer checks on the ID that they are 18 or older.

## Acceptance criteria

- **AC-1:** Given Farhan sends his own ID and selfie and submits, then his check is in the same queue, marked as `representative`.
- **AC-2:** Given Bilal opens it, then he sees Farhan's name, ID and selfie, and nothing of Ali's profile.
- **AC-3:** Given Bilal approves, then Farhan is `verified`. Ali's status doesn't change, and the other way round.
- **AC-4:** Given he rejects, then Farhan sees the reason, is notified and can send again, as in M3-03.
- **AC-5:** Given Farhan also uploads Ali's ID, then the two never mix: each has its own endpoints and files.
- **AC-6:** Given Ali removes Farhan, then Farhan stays verified, and can use that for another candidate.
- **AC-7:** Given Farhan has not saved his name, then he can't submit. While his check is pending, he can't change it.
- **AC-8:** Given Farhan is verified as a representative, then he may use the same ID for a candidate profile of his own in another account. Two representatives can't use the same ID.
- **AC-9:** Given Hafsa is a candidate, when she uses these endpoints, then she is refused.

## Affected modules

`internal/verification` (the same functions, for either person), `internal/admin`, `internal/accounts`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/representative/identity` | none | `200` as `GET /api/v1/identity`, plus `status`, `inReview`, `reason`, `final`, `canSubmit` |
| `PUT /api/v1/representative/identity/document` | `{ "type", "country" }` | `204` |
| `PUT /api/v1/representative/identity/images/{kind}` | The picture | `204` |
| `POST /api/v1/representative/identity/submit` | none | `204` |

In the queue, `gender`, `dateOfBirth`, `candidateId` and `mainPhoto` are `null` for a representative, and `representativeId` is filled in.

## Data and transaction behaviour

- `identity_files` and `identity_checks` can now belong to a candidate or a representative, always exactly one. `representatives` gets a `verification_status`.
- In the audit log, the target is the representative's account ID.
- The limit of 30 images a day counts for each person.

## Authorization behaviour

Only the representative, for themselves. Every role can do it, also a wali. The candidate can't see the ID or the reason.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7, no name | `409` | "Please add your own name first." |
| AC-9 | `409` | "Only a representative can do this." |

Everything else is as in M2-18, M3-01 and M3-02.

## Observability behaviour

As in M2-18 and M3-02.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database, a fake R2, Expo and email service | `internal/verification`, `internal/admin` |
| Real use | Owner, with a representative account | By hand |

Decided while building:

- A representative can send images before saving a name, because only submitting needs it (AC-7). From the first document or image on, the account can't become a candidate account, or the images would belong to nobody.
- While the check is pending, saving the name is refused even if it is the same name.
- The profile history says nothing about a representative's own ID, because the candidate reads it.
- `documentExpiresOn` and `identityChange` come with M3-11 and M3-10, as in `GET /api/v1/profile/review`.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 (sending) | The endpoints did not exist (404) | pass |
| AC-7 (changing the name) | The name was changed (204) | pass |
| AC-1 (queue), AC-2 to AC-6, AC-7 (submitting), AC-8, AC-9 | Passed at once: written after the shared code | pass |
| Real use | Owner, with a representative account | not yet run |
