# M3-03: Verification status

Status: implemented

## Goal

The user sees the result of the identity check and why it was rejected, and can send it again (UF-01).

## Non-goals

- The result of the profile review: M3-05.
- An appeal against a final rejection: M7-04.
- An email with the reason. The notification is general, and the reason is only in the app.

## Acceptance criteria

- **AC-1:** Given Bilal rejected Hafsa's selfie as unclear, when she opens her status, then she sees `resubmission_required` with the reason `selfie_unclear`.
- **AC-2:** Given that, when she takes a new selfie and submits, then she is `pending` again, and the queue has a new check with the new selfie.
- **AC-3:** Given the reason was `details_mismatch`, then she can correct her name, gender or date of birth and submit again.
- **AC-4:** Given she changes nothing and submits again, then it is accepted, because the officer may have made a mistake.
- **AC-5:** Given the rejection is final, then `canSubmit` is false, and submitting and sending images are refused.
- **AC-6:** Given Bilal decides, then Hafsa gets one notification. It doesn't say what was decided.
- **AC-7:** Given Farhan manages the profile, then he sees the same status and reason in the app, but gets no notification.
- **AC-8:** Given only the identity was rejected, when she submits again, then her place in the profile review stays as it was.

## Affected modules

`internal/verification`, `internal/admin`, `internal/notify`, `openapi.yaml`. No migration and no new dependency.

## API contract

`GET /api/v1/profile/review`: `identity` also gets `reason` and `final`. `reason` is `null` unless the newest check was rejected. The apps write the text for each reason, so it can be translated.

New notification `review_updated`: "There is news about your Ejaab review."

## Data and transaction behaviour

- The reason comes from the newest check. Older checks stay as a record.
- The notification is sent after the decision is saved.

## Authorization behaviour

As in M3-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-5 | `409` | "Your identity could not be verified. Please contact support." |

## Observability behaviour

Nothing new. Never log a reason together with a person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5, AC-7, AC-8 | HTTP with the local database and a fake R2 server | `internal/verification` |
| AC-6 | HTTP with a fake Expo and email service | `internal/admin` |
| Real use | Owner, with a phone and the dashboard | By hand |

Decided while building:

- After a final rejection, choosing the same document again is still accepted, because it changes nothing (as in M3-01). Another document and every image are refused.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The answer had no reason | pass |
| AC-2 to AC-4, AC-7 (status), AC-8 | Passed at once: the code for AC-1 also let people send again | pass |
| AC-5 | Images were accepted, and submitting had another message | pass |
| AC-6, AC-7 (no notification) | No notification was sent | pass |
| Real use | Owner, with a phone and the dashboard | not yet run |
