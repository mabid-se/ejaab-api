# M3-01: Submit for verification

Status: implemented

## Goal

A finished profile is sent for review with one tap. That starts the identity check and the profile review (DEC-011, UF-01).

## Non-goals

- The decisions of the reviewers: M3-02 and M3-05. Reasons and sending again: M3-03.
- A representative's own ID: M3-08. A change after verification: M3-10.

## Acceptance criteria

- **AC-1:** Given Hafsa's profile, ID images and selfie are complete, when she submits, then identity and profile are both `pending`.
- **AC-2:** Given her profile has no photo or her ID has no front, when she submits, then it is refused, and every missing thing is named.
- **AC-3 (AC-ROL-006):** Given Ali has not agreed to the profile Farhan made, or has not taken the selfie, when Farhan submits, then it is refused.
- **AC-4:** Given Ali finished the consent step, when Farhan submits as Full manager, then it works, Ali is notified and the history shows it. An Assistant or Wali gets `403`.
- **AC-5:** Given Hafsa's identity is `pending`, when she changes her name, gender, date of birth, document or an image, then it is refused. Everything else can still be changed.
- **AC-6:** Given her identity is `verified`, when she sends a new document or image, then it is refused.
- **AC-7:** Given she submits twice, also at the same moment, then the second one is refused and there is one check.
- **AC-8:** Given a profile was never submitted, then its statuses are `not_submitted` and `draft`. This also counts for every existing profile.

## Affected modules

`internal/verification`, `internal/profiles`, `internal/accounts` (AC-5), one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/review` | none | `200` `{ "identity": { "status", "inReview" }, "profile": { "status" }, "canSubmit" }` |
| `POST /api/v1/profile/submit` | none | `204` |

- Identity: `not_submitted`, `pending`, `verified`, `resubmission_required`, `rejected`, `expired`. Profile: `draft`, `pending`, `approved`, `rejected`.
- `inReview` is true while an officer still has to decide. A verified person stays `verified` during a later check (M3-10, M3-11), so the app needs this to show it.
- `canSubmit` is true when nothing is missing and there is something to send.
- The history gets the action `profile_submitted`.

## Data and transaction behaviour

- `candidates` gets `verification_status` and `approval_status`.
- New table `identity_checks`: one row per submission, with a copy of the name, gender, date of birth, document and file IDs, and later the decision. A reviewer always sees what was sent.
- New table `profile_reviews`: one row per thing a moderator must look at. Its `kind` is `profile` here. M3-07 and M3-10 add more kinds.
- An old ID file is deleted only when no pending check and no newest approved check uses it. This changes AC-3 of M2-18.
- The candidate row is locked while submitting (AC-7).

## Authorization behaviour

Submitting: the candidate, or a representative with `edit_profile`. Reading the statuses: the candidate and every active representative.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-3 | `400` | One entry per missing thing: the names from `missing`, or `document`, `front`, `back`, `selfie`, `consent`. Message: "This is still needed." |
| AC-5 | `409` | "We are checking your identity. You can change this afterwards." |
| AC-6 | `409` | "Your identity is already verified." |
| AC-7, or nothing to send | `409` | "There is nothing to submit." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log what is missing or a person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database and a fake R2 server | `internal/verification` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided by the owner on 2026-12-29: A Full manager may submit, after the candidate has agreed and taken the selfie.

Decided while building:

- Without a chosen document, `document` and `front` are named as missing. `back` is named only when the document needs one.
- Choosing the same document again changes nothing, so it is accepted during and after a check.
- Ali is notified with the general text of M2-21, so at most once an hour, as for every change by a representative.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-4, AC-7, AC-8 | The endpoints were empty | pass |
| AC-5, AC-6 | The changes were accepted | pass |
| Old ID files | The setup failed, because nothing could be submitted yet | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
