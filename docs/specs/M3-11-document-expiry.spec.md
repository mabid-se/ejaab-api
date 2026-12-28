# M3-11: Document expiry

Status: implemented

## Goal

When a verified ID document expires, the person must verify again with a valid one (DEC-098, FR-IDV-030).

## Non-goals

- Regular re-checks without a reason (FR-IDV-031).
- What an expired user can still do in chats: M6 uses the check of M3-12.

## Acceptance criteria

- **AC-1:** Given Ali's CNIC expires in 30 days (a setting), then he is reminded once, and can already send a new document. His profile stays live.
- **AC-2:** Given it expired yesterday and he sent nothing, then his status is `expired`, his profile is no longer discoverable, and he is notified.
- **AC-3:** Given his new document waits for an officer when the old one expires, then he stays `verified` until the decision.
- **AC-4:** Given the officer approves the new document, then he is `verified` and discoverable again, without a new profile review. The check was marked as `expiry`.
- **AC-5:** Given the officer rejects it, then he sees the reason and can send another one. He is `expired` once the old document has expired, or `rejected` if the reason is final.
- **AC-6:** Given his ID has no expiry date, then nothing happens.
- **AC-7:** Given he submits without a new front image, then it is refused.
- **AC-8:** Given Farhan is a verified representative, then the same counts for him, and only his own status changes.
- **AC-9:** Given the job stops halfway and runs again, then nobody is notified twice.

## Affected modules

`internal/verification`, `internal/notify`, `internal/settings`, `main.go` (the job), one migration, `openapi.yaml`. No new dependency.

## API contract

- `GET /api/v1/profile/review` (in `identity`) and `GET /api/v1/representative/identity` get `documentExpiresOn`, a date or `null`.
- From the day of the reminder on, images and submitting are allowed again.
- New notification `document_expiry`: "Please check your ID document in Ejaab."

## Data and transaction behaviour

- New setting `document_reminder_days` with the value `30`. Admins can change it to any whole number from 1 to 90, as in M2-22.
- `identity_checks` gets the time of each of the two notifications. It is saved before sending, as in M2-22.
- The job runs once a day at 05:00 UTC (10:00 in Pakistan). It works in parts, so it stays under the limit of 4 minutes (M2-24).
- A document is valid up to and including its last day, in UTC.

## Authorization behaviour

Not applicable: it runs by itself.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `front`: "This is still needed." |
| Notification refused, or database down | none | As in M2-22 |

## Observability behaviour

Log how many documents expired and how many people were reminded. Never log who.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6, AC-8, AC-9 | The job with the local database, a set date, and a fake Expo and email service | `internal/verification` |
| AC-7 | HTTP | `internal/verification` |
| Real use | Owner approves a made-up ID that expires tomorrow | By hand |

Decided by the owner on 2026-12-29: The profile is hidden when the ID expires, unless a new one already waits for an officer.

Decided while building:

- A new document means a new front image. A changed name that waits with the old document does not keep the person `verified`. After the reminder, a changed name needs a new front image too.
- While an officer checks something, nobody is reminded, because they can't send anything. They are reminded after the decision.
- A corrected profile can be sent without the new document, which may not be needed for weeks.
- If the officer rejects the new document after the old one expired, the person is `expired` at once. The next run also sends them `document_expiry`, once, unless a new document waits again.
- A changed name that comes with a new document has the kind `change`, so the officer sees the old name.
- The job expires everyone first, and then sends for at most 3 minutes. The rest is sent the next day. A profile is hidden at the first run after the last day, so up to 5 hours into the next day (UTC).

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-3, AC-7 to AC-9 | The job was empty, and the answers had no `documentExpiresOn` | pass |
| AC-4 | The kind was `first` | pass |
| AC-5 | The status stayed `verified` after the old document had expired | pass |
| AC-6 | The answer had no `documentExpiresOn` | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, with a made-up ID that expires tomorrow | not yet run |
