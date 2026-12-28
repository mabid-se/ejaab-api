# M3-02: Verification queue

Status: implemented

## Goal

A Verification Officer compares the ID, the selfie and the entered details, and approves or rejects them (DEC-096, DEC-097, DEC-104).

## Non-goals

- Telling the user, and sending again: M3-03. Bans that use the fingerprint: M7-03.
- An appeal against a final rejection: M7-04.
- Reading the ID by computer. The officer types the number and the expiry date.

## Acceptance criteria

Bilal is a Verification Officer. Omar is a Moderator.

- **AC-1:** Given three people submitted, when Bilal opens the queue, then he sees them, the oldest first.
- **AC-2:** Given Bilal opens Hafsa's check, then he sees the ID images, selfie, main photo, name, gender and date of birth, and the audit log says that he viewed it. If that can't be saved, he sees nothing.
- **AC-3:** Given everything matches, when he types the document number and expiry date and approves, then Hafsa is `verified`.
- **AC-4 (AC-IDV-001):** Given the date he types is in the past, then approving is refused. He rejects with "Document expired".
- **AC-5:** Given he rejects because a picture is unclear, then her status is `resubmission_required`. For a final reason it is `rejected`, and she can't send again.
- **AC-6:** Given another candidate is already verified with the same document, when he approves, then it is refused, and he can reject with `already_used`.
- **AC-7:** Given two officers decide at the same moment, then the first one counts and the second gets `409`.
- **AC-8:** Given Omar or a Support user tries any of this, then they get `403`.
- **AC-9:** Given the document number was saved, then only its fingerprint is in the database, never the number.

## Affected modules

`internal/admin`, `internal/verification`, `internal/config`, `.env.example`, one migration, `openapi.yaml`. No new dependency. New optional variable `ID_FINGERPRINT_KEY`.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/admin/identity-checks?page=1` | none | `200` `{ "data": [{ "id", "kind", "name", "submittedAt" }], "meta" }`, 50 on a page |
| `GET /api/v1/admin/identity-checks/{id}` | none | `200` with `document`, `images` (`front`, `back`, `selfie`, `mainPhoto`), `firstName`, `lastName`, `gender`, `dateOfBirth`, `candidateId` |
| `POST /api/v1/admin/identity-checks/{id}/approve` | `{ "documentNumber", "expiresOn", "noExpiry" }` | `204` |
| `POST /api/v1/admin/identity-checks/{id}/reject` | `{ "reason" }` | `204` |

- `kind`: `first` here. M3-08, M3-10 and M3-11 add `representative`, `change` and `expiry`.
- Can send again: `document_expired`, `document_not_accepted`, `document_unclear`, `selfie_unclear`, `selfie_mismatch`, `details_mismatch`. Final: `under_18`, `fake_document`, `already_used`.
- `noExpiry: true` is for documents without an expiry date, such as a lifetime CNIC. Image links work for 15 minutes.

## Data and transaction behaviour

- `identity_checks` gets the status, reason, admin, decision time, expiry date and number fingerprint.
- The fingerprint is an HMAC (a scramble that needs a secret key) of the type, country and number, without spaces and hyphens. A plain scramble is not enough, because all CNIC numbers can be tried in a short time.
- The key must never change, or old fingerprints no longer match.
- New audit actions: `identity_viewed`, `identity_approved`, `identity_rejected`. The target is the candidate's ID, never a name. Decision and entry are saved together.

## Authorization behaviour

List and decisions need `review_identity`. Opening a check needs `view_id_documents`. Deleted profiles are not in the queue.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Bad number, date or reason | `400` | Names the field |
| AC-4 | `400` | Field `expiresOn`: "This document has expired. Please reject it." |
| AC-6 | `409` | "This document is already used by another profile." |
| AC-7 | `409` | "This was already decided." |
| Unknown ID | `404` | "Check not found." |
| R2 or the fingerprint key is not set up | `503` | "This is not available right now. Please try again." |

## Observability behaviour

Log the cause of a `500` or `503` with the check's ID. Never log a link, number, reason or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database and a fake R2 server | `internal/admin` |
| Real use | Owner, from `ejaab-admin`, with made-up pictures | By hand |

Decided by the owner on 2026-12-29: The final reasons are `under_18`, `fake_document` and `already_used`. Two candidate profiles can't use the same ID.

Decided while building:

- A document number has 4 to 30 letters A to Z or digits, after spaces and hyphens are removed. Capitals make no difference.
- A document is valid up to and including its last day, in UTC, as in M3-11. `expiresOn` and `noExpiry: true` together are refused.
- A deleted profile doesn't block its document for another profile. Bans come in M7-03.
- A check that was already decided can't be opened either: `409`, as in the contract.
- The server doesn't start with an `ID_FINGERPRINT_KEY` shorter than 32 characters.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-9 | The endpoints did not exist | pass |
| Short fingerprint key | It was accepted | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-admin` | not yet run |
