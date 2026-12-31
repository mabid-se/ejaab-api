# M5-02: Daily invitation limits

Status: implemented

## Goal

A candidate and their representatives together send a limited number of invitations a day, and admins can change the number (DEC-055, DEC-117).

## Non-goals

- A second, lower number for the free tier: M14. In the free year everyone has the same limit.

## Acceptance criteria

- **AC-1 (AC-MAT-004):** Given a limit of 10, and Farhan sent 6 and Ali's mother 4 for Ali today, then the next one for Ali is refused, whoever sends it.
- **AC-2:** Given it is a new day in Pakistan, then Ali can send again.
- **AC-3:** Given he withdraws an invitation, then it still counts for that day. Otherwise the limit could be avoided.
- **AC-4:** Given one is left, when Ali and Farhan send at the same moment, then only one is sent.
- **AC-5 (AC-MAT-005, AC-ADM-004):** Given an admin changes the limit from 10 to 15, then it counts from the next request, and the change is in the audit log.
- **AC-6:** Given an admin enters anything but a whole number from 1 to 100, then it is refused. So it is never unlimited.
- **AC-7:** Given Ali opens his sent invitations, then he sees how many he can still send today, never below 0.
- **AC-8:** Given a refused invitation, then it doesn't count.

## Affected modules

`internal/invitations`, `internal/settings`, one migration, `openapi.yaml`. No new dependency.

## API contract

- `GET /api/v1/invitations/sent` gets `leftToday`, a number next to `data`.
- New setting `daily_invitations`, `30` at first. It appears in the admin settings by itself.

## Data and transaction behaviour

Nothing extra is stored: the API counts the candidate's invitations of today. The candidate's row is locked while counting and saving (AC-4).

## Authorization behaviour

Sending: as in M5-01. The setting: `manage_settings`, as for the other settings.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-1 | `429` | "You have sent all invitations for today. Please try again tomorrow." |
| AC-6 | `400` | Field `value`: "Please enter a whole number from 1 to 100." |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-7, AC-8 | HTTP with the local database and a fake clock; AC-4 sends two together | `internal/invitations` |
| AC-5, AC-6 | HTTP | `internal/admin` |
| Real use | Owner, from `ejaab-mobile` and `ejaab-admin` | By hand |

Decided by the owner on 2026-12-31: One setting, 30 at first, from 1 to 100. The day is the day in Pakistan, and withdrawn invitations count.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | The eleventh invitation was sent | pass |
| AC-2 | Yesterday's invitations still counted | pass |
| AC-3, AC-7, AC-8 | No `leftToday` in the sent list | pass |
| AC-4 | Passed at once, with the lock of M5-01. Both were sent when the test ran without the lock | pass |
| AC-5, AC-6 | "Setting not found." | pass |

Decided while building:

- The daily limit is checked last. So someone who is not available, or already invited, gives that message, also when none are left.
- If an admin lowers the limit below what was sent today, `leftToday` is 0.
