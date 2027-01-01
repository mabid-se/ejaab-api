# M5-07: Expiry and second invitation

Status: implemented

## Goal

An invitation without an answer expires after 90 days. The sender can try once more, and after that the person is hidden from them (DEC-056).

## Non-goals

- Telling anyone that it expired: the sender sees it in the list.
- A reminder before it expires: M5-06.

## Acceptance criteria

- **AC-1 (AC-INV-004):** Given Ali's invitation to Sara has waited 90 days, then it is `expired`, it leaves her list, he still finds her, and he can invite her once more.
- **AC-2 (AC-INV-005):** Given the second one expires too, then he no longer finds her, exactly as after a rejection, and she still finds him.
- **AC-3:** Given one expired and he withdrew another, then only the expired one counts for AC-2. Withdrawn ones only count for the two in 30 days (M5-04).
- **AC-4:** Given Sara invites Ali after that, or accepts one from him, then his expired invitations from before no longer count for AC-2. If she was hidden from him, he finds her again.
- **AC-5:** Given she accepts at the moment the job runs, then only one of the two happens.
- **AC-6:** Given the job stops halfway and runs again, then nothing is done twice.
- **AC-7:** Given an admin changes 90 to 60, then it counts from the next run, also for invitations that wait already. Only whole numbers from 1 to 365 are accepted.
- **AC-8:** Given Ali's sent list, then an expired invitation shows `expired` and the card, or `unavailable` if she is not available to him.

## Affected modules

`internal/invitations`, `internal/settings`, `main.go` (the job), one migration, `openapi.yaml` (the list of settings). No new dependency.

## API contract

No endpoint. New setting `invitation_expiry_days`, `90` at first.

## Data and transaction behaviour

- The job `invitation_expiry` runs every day at 05:00 UTC, before the reminders. Each invitation is one transaction, with its history (M5-11).
- AC-2 adds a row to `relationship_events` with the new kind `invitations_expired`. It has no account, because the system did it. The view `exclusions` treats it like a rejection.
- An invitation from Sara undoes that row, as in M5-05.

## Authorization behaviour

Not applicable: it runs by itself. The setting needs `manage_settings`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `value`: "Please enter a whole number from 1 to 365." |

## Observability behaviour

Log how many invitations expired. Never log whose.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6, AC-8 | The job with the local database and a set date; AC-5 runs both together | `internal/invitations` |
| AC-7 | HTTP | `internal/admin` |
| Real use | Owner sets 1 day and waits a day | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-8 (the job and the lists) | failed, because the job did nothing yet | pass |
| AC-7 (the setting) | `404`, no such setting | pass |

Built like this, where the spec left it open:

- Expired invitations stay in the sent list, also after he invites her again. So she can be in it twice.
- An invitation also expires, and counts for AC-2, when one of the two was hidden or not available while it waited.
- If the job can't finish, it is tried again after 5 minutes and continues with what is left.

Decided by the owner on 2026-12-31: Two expired invitations hide the person. Withdrawn ones don't count for that.
