# M3-10: Pending profile changes

Status: implemented

## Goal

A changed name, gender, date of birth or main photo waits for a check. Until then the profile stays live with the old, verified one (DEC-123, UF-08).

## Non-goals

- The warning: M3-09, built in the same session. An expired document: M3-11.

## Acceptance criteria

- **AC-1:** Given Ali confirmed a new surname, then his profile stays live with the old one, and he sees that the change is not sent yet.
- **AC-2:** Given his new ID shows the new name, when he sends its images and submits, then an officer sees the old and new details, marked as `change`. A new ID is optional.
- **AC-3:** Given the officer approves, then the new surname is live. If they reject, the old one stays, Ali stays `verified`, and he can correct the change and submit again. With a final reason (M3-02), such as `under_18`, he becomes `rejected`.
- **AC-4:** Given a change is not sent yet, then Ali can replace or cancel it. While an officer checks it, he can do neither.
- **AC-5:** Given he changes his name and city together, then the city is live at once and only the name waits.
- **AC-6:** Given the gender changes, then the answers and preferences that belong to the old gender are removed on approval, not before.
- **AC-7:** Given he confirmed another main photo, then a moderator sees it next to the selfie. The current main photo stays first until it is approved. Nothing needs to be submitted.
- **AC-8:** Given the moderator rejects it, then the photo stays in the album, but not as the main photo, and Ali sees the reason. With the reason `photo_not_allowed` it is removed.
- **AC-9:** Given he removes a photo that waits to be the main one, or chooses another, then the old request is gone.
- **AC-10:** Given Farhan is a verified representative and changes his own name, then AC-1 to AC-4 count for him too.

## Affected modules

`internal/profiles`, `internal/accounts`, `internal/verification`, `internal/admin`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `DELETE /api/v1/profile/identity-change` | none | `204` |
| `DELETE /api/v1/representative/identity-change` | none | `204` |

- `GET /api/v1/profile/review` and `GET /api/v1/representative/identity` get `identityChange`: `null`, or `{ "status": "not_sent" or "in_review", "fields": ["lastName"], "firstName", "lastName" }`. It never holds the date of birth.
- Submitting uses the endpoints of M3-01 and M3-08.
- In the identity queue, a check gets `current` with the old name, gender and date of birth, or `null`.
- `GET /api/v1/profile/review` gets `rejectedEdits`: the last 10, as `{ "kind", "field", "reasons", "note", "decidedAt" }`. Here only main photos (AC-8); M3-07 adds photos and texts.
- Ali gets the notification `review_updated` after each decision.
- `Photo` gets `waitingAsMain`. The profile queue gets the kind `main_photo`, with the new photo and the selfie.

## Data and transaction behaviour

- New table `identity_changes`: the new details of a candidate or representative, until they are approved or cancelled.
- The approved check keeps its files until a newer one is approved, so a rejected change never replaces a good ID.
- With a change waiting, new images are allowed again (changes AC-6 of M3-01).

## Authorization behaviour

The candidate, or `edit_profile` for a name and `upload_photos` for a main photo. Only the candidate can change gender and date of birth, or cancel a change that has one of them.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-4, while it is checked | `409` | "We are checking your identity. You can change this afterwards." |
| Nothing to cancel | `409` | "There is no change to cancel." |

## Observability behaviour

As in M3-02 and M3-05.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP with the local database and a fake R2 server | `internal/profiles`, `internal/verification`, `internal/admin` |
| Real use | Owner, with a phone and the dashboard | By hand |

Decided by the owner on 2026-12-29: A moderator always looks at a new main photo of a live profile. A changed gender also needs an ID check (DEC-194).

Decided while building:

- What waits is exactly what the user sent last: first name and surname together, and gender and date of birth together. Sending the live details again changes nothing and cancels nothing, because the app sends the name with every change of the city. To take a change back, the user cancels it.
- The same for the main photo: an order that starts with the current main photo doesn't end the request.
- After a cancelled change, a new ID that was already sent stays as the one for the next check. The approved check keeps its own images.
- When a newer check is approved, the images that only the older one used are deleted.
- After a final rejection the change is deleted too, because nothing can be sent any more.
- The history has the change when it is confirmed or cancelled (`profile_changed`), not when it goes live.
- A main photo is in the queue also when the identity has expired, as M3-07 says for edits.
- Approving or rejecting a main photo is in the audit log as `profile_approved` or `profile_rejected`.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-5, AC-7 (choosing), AC-9 | The change went live at once | pass |
| AC-2 to AC-4, AC-10 (what the user sees) | Written before the code, first run after it | pass |
| AC-2, AC-3, AC-6 to AC-8 (deciding) | Nothing went live, the status changed, and the profile was rejected instead of the photo | pass |
| Saving and deciding at the same moment | The two blocked each other (`500`) | pass |
| Migrations | Up, down and up again on a local database | pass |
| Real use | Owner, with a phone and the dashboard | not yet run |
