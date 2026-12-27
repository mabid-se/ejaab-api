# M2-22: Consent reminder

Status: implemented

## Goal

If the candidate has not finished the consent step 14 days after the link was made, the representative gets a reminder (DEC-048, FR-ROL-023).

## Non-goals

- Reminding the candidate: we may not have their address, and they have not agreed to hear from us.
- Deleting drafts that nobody ever answers. M7-10 should decide how long we keep them.

## Acceptance criteria

- **AC-1 (AC-ROL-007):** Given Ali has not used his link for 14 days, then Farhan gets a reminder within a day, and the draft stays private.
- **AC-2:** Given Ali agreed but has not taken his selfie after 14 days, then Farhan gets the reminder too.
- **AC-3:** Given Farhan was reminded, then he is not reminded again for the same link. If he makes a new link, a new period of 14 days starts.
- **AC-4:** Given the consent step is complete, or the draft was cancelled or refused, then there is no reminder.
- **AC-5:** Given an admin changes the 14 days to 7, then the next run uses 7, and the change is in the audit log. Only whole numbers from 1 to 90 are accepted.
- **AC-6:** Given the job stops halfway and runs again, then nobody gets a second reminder.

## Affected modules

`internal/jobs`, `internal/accounts` (the query), `internal/settings`, one migration that adds the setting `consent_reminder_days` with the value `14`. No new dependency.

## API contract

No new endpoint. The new setting appears in the admin settings. The notification says "A profile you manage is still waiting for the candidate." and has the type `consent_reminder`.

## Data and transaction behaviour

- `links` gets a "reminded" time. It is saved before sending, so a reminder can be lost in a crash but is never sent twice.
- The job runs once a day. A link itself always lasts 14 days (M2-19), whatever the setting.

## Authorization behaviour

Not applicable: it runs by itself. The setting needs `manage_settings`.

## Error behaviour

| Case | Result |
| --- | --- |
| One reminder can't be sent | Logged, and the others are still sent |
| Database down | The job fails and is tried again (M2-24) |
| A bad setting value | `400`, field `value`: "Please enter a whole number from 1 to 90." |

## Observability behaviour

Log how many reminders were sent. Never log who got one.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-6 | The job with the local database, links with an old date, and fake Expo and email | `internal/accounts` |
| AC-5 | HTTP and the job | `internal/admin`, `internal/accounts` |
| Real use | Owner sets the period to 1 day on `ejaab-dev` | By hand |

Decided while building:

- The job runs every day at 05:00 UTC, which is 10:00 in Pakistan.
- Only the newest link of a candidate counts. A representative who never made a link is not reminded.
- After the candidate agreed, only the representative they agreed to is reminded, and not if the candidate removed them. Someone who was invited later is not reminded.
- If Expo or the email service refuses a reminder, that one is lost, because it may never be sent twice. The job then stops and is tried again (M2-24), so the others are not lost too.

Results (2026-12-28):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-3, AC-6 | The job was empty: nobody was reminded | pass |
| AC-4 | Passed with the empty job too, because nobody may be reminded | pass |
| AC-5 | The job was empty, and the setting did not have its 1 to 90 check | pass |
| Error table | No error for a broken setting or without a database | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, with the period at 1 day on `ejaab-dev` | not yet run |
