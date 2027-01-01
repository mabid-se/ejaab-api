# M5-06: Invitation reminders

Status: implemented

## Goal

Someone who has not answered an invitation is reminded after 7 and after 30 days (DEC-066).

## Non-goals

- Reminding the sender, or the recipient's representatives: only the candidate can answer.
- Switching reminders off: M6-11.

## Acceptance criteria

- **AC-1:** Given Ali's invitation to Sara has waited 7 days, then she gets one general notification, without a name. After 30 days she gets a second one, and then no more.
- **AC-2:** Given several invitations are due on the same day, then she gets one notification.
- **AC-3:** Given she answered, or it was withdrawn or closed, then there is no reminder.
- **AC-4:** Given Ali is not available to her now, for example because he hid his profile, then she is not reminded about him.
- **AC-5:** Given the job stops halfway and runs again, then nobody is reminded twice.
- **AC-6:** Given the server was off for weeks and both reminders are due, then she gets one, not two.
- **AC-7:** Given an admin changes 7 to 5, then it counts from the next run, also for invitations that wait already. Only whole numbers from 1 to 90 are accepted.

## Affected modules

`internal/invitations`, `internal/settings`, `internal/notify`, `main.go` (the job), one migration, `openapi.yaml` (the list of settings). No new dependency.

## API contract

- No endpoint. New settings `invitation_reminder_days` (`7`) and `invitation_second_reminder_days` (`30`).
- New notification `invitation_reminder`: "An invitation is waiting for your answer."

## Data and transaction behaviour

- `invitations` gets the time of each of the two reminders. It is saved before sending, as in M2-22, so a reminder can be lost but never doubled.
- The job `invitation_reminders` runs every day at 05:00 UTC, which is 10:00 in Pakistan, so nobody is woken at night. It works in parts and stays under 4 minutes.

## Authorization behaviour

Not applicable: it runs by itself. The settings need `manage_settings`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `value`: "Please enter a whole number from 1 to 90." |

## Observability behaviour

Log how many people were reminded. Never log who.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6 | The job with the local database, a set date and a fake Expo | `internal/invitations` |
| AC-7 | HTTP | `internal/admin` |
| Real use | Owner sets 1 day and waits a day | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-4 to AC-7 (the job) | failed, because the job did nothing yet | pass |
| AC-3 | The answer during the job failed. The rest passed from the start: it only guards that nobody is reminded after an answer | pass |
| AC-7 (the settings) | `404`, no such setting | pass |

Built like this, where the spec left it open:

- "The same day" is a day in Pakistan. An invitation that becomes due after she was already reminded that day waits until the next day.
- An invitation of someone who is not available now keeps its reminder. She gets it when he is available again.
- If an admin makes the second period shorter than the first, or the same, there is only one reminder.
- After 3 minutes of sending the job stops, and whoever is left is reminded the next day.
