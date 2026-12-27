# M2-24: Scheduled-job runner

Status: implemented

## Goal

The API can run tasks at set times, such as a daily reminder. It tries again after a failure and tells an admin when a task keeps failing (DEC-154, NFR-012).

## Non-goals

- The tasks themselves. M2-22 adds the first one; invitations, recommendations and retention follow later.
- A screen for admins, or starting a job by hand.
- A separate program or outside service.

## Acceptance criteria

- **AC-1:** Given a job runs every day, then it runs once a day, also when the server restarts in between.
- **AC-2:** Given the server was off when a job was due, when it starts, then the job runs soon, once.
- **AC-3:** Given a job fails, then it is tried again after 5 minutes, then after 15.
- **AC-4:** Given it fails a third time, then every Super Admin gets an email with the job's name, and the job waits for its next normal time.
- **AC-5:** Given it still fails the next day, then there is one email a day at most. Given it works again, then the count starts again at zero.
- **AC-6:** Given a job crashes, then it counts as a failure, and the server and other jobs keep running.
- **AC-7:** Given two servers run at the same time, then each job still runs only once.
- **AC-8:** Given the database or email service is down, then the runner logs it and keeps going.

## Affected modules

New folder `internal/jobs`, `internal/notify` (the email), `main.go` (starts the runner), one migration. No new dependency: Go's built-in timer is enough.

## API contract

Not applicable: no endpoint.

## Data and transaction behaviour

- New table `jobs`: name, next run, failures in a row, last success, last alert.
- Once a minute the runner looks for jobs that are due. It locks the job's row while the job runs, and skips a row that another server has locked (AC-7).
- A server can stop in the middle of a job, so each job must be safe to run again. Every job's spec must say how.

## Authorization behaviour

Not applicable: nobody can call it. Only Super Admins get the email.

## Error behaviour

The email says which job failed and that the cause is in the server log. It has no error text, because that can hold personal data.

## Observability behaviour

Log each run with the job's name, duration, and success or the cause of the failure.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | Local database, a fake clock, test jobs and a fake email service | `internal/jobs` |
| Real use | The first real job, in M2-22 | By hand |

Decided while building:

- Each job has a fixed normal time (UTC), such as every day at 05:00, which is 10:00 in Pakistan. A new job first runs at its next normal time, not at once.
- After the third failure, the next normal time gives three new tries: at once, after 5 minutes and after 15.
- "One email a day" is for each job, and a day is a UTC day. If no Super Admin could be emailed, the next three failures try the email again.
- A job can take at most 4 minutes, and then it counts as failed. The other jobs wait for it, and Neon can close a transaction that is idle for 5 minutes. A job with more work must do it in parts.
- The list of jobs in `main.go` is empty until M2-22.

Results (2026-12-28):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-8 | The runner was empty: no job ran | pass |
| The real clock: a job that is due a minute later | Checked once by hand | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | The first real job, in M2-22 | not yet run |
