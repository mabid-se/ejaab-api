# M4-11: Daily recommendation job

Status: implemented

## Goal

Every night each candidate gets a small set of people who fit them (DEC-100).

## Non-goals

- Showing them: M4-12. Close matches: M4-13.
- A notification about new recommendations. Learning from behaviour (DEC-101).
- Other time zones: only Pakistan is open.

## Acceptance criteria

- **AC-1:** Given Ali and Hafsa pass each other's Mandatory preferences and her score is at least the minimum, then she can be in his set. Otherwise she can't.
- **AC-2 (AC-AI-003):** Given 30 people fit, then he gets the best 10, the highest score first. When equal, the newest profile comes first.
- **AC-3:** Given people he was never recommended, then they come before all others. If there are fewer than 10, the set is filled with those he was shown longest ago.
- **AC-4:** Given nobody fits, then his set is empty, and nobody is added just to fill it.
- **AC-5:** Given exclusions (M4-02), then those people are never in the set.
- **AC-6:** Given Ali's own profile is not discoverable, then he gets no set.
- **AC-7:** Given the job stops halfway and runs again, then finished sets stay the same, and the others are made.
- **AC-8:** Given an admin changes the number from 10 to 5, then the next sets have at most 5. Only whole numbers from 1 to 20 are accepted.
- **AC-9:** Given one candidate's set fails, then the others are still made, and the job counts as failed, so that it is tried again.

## Affected modules

`internal/matching`, `internal/settings`, `main.go` (the job), one migration, `openapi.yaml` (the list of settings). No new dependency.

## API contract

No endpoint. New setting `daily_recommendations`, `10` at first.

## Data and transaction behaviour

- New table `recommendations`: viewer, recommended candidate, the day it was last shown, place in the set. One row per pair, so the table stays small and knows who was shown longest ago.
- The job `daily_recommendations` runs at 22:00 UTC, which is 03:00 in Pakistan. The day is the day in Pakistan.
- Each set is saved in its own transaction, and a candidate who already has a set for today is skipped. This makes the job safe to repeat.
- It loads all discoverable candidates into memory once. That is fine for some thousands of people. The log shows the duration, so we see in time when it needs a better way: a job may take at most 4 minutes.

## Authorization behaviour

Not applicable: nobody can call it. The setting needs `manage_settings`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-8 | `400` | Field `value`: "Please enter a whole number from 1 to 20." |

## Observability behaviour

Log how many sets were made, how many are empty and how many failed. Never log who was recommended to whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-7, AC-9 | Local database, a fake clock and made-up people | `internal/matching` |
| AC-8 | HTTP | `internal/admin` |
| Speed | 2,000 made-up people, measured once | By hand |

Decided by the owner on 2026-12-30: 10 a day at first. New people come first, then those shown longest ago. Only people whose own profile is discoverable get a set.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-3, AC-5, AC-7, AC-9 | An empty job: no sets, no error | pass |
| AC-4, AC-6 | Passed at once: the empty job makes no sets | pass |
| AC-8 | The setting did not exist: `404` | pass |
| Speed | 2,000 people with 12 preferences each: 9 seconds, on a local database | |

Decided while building:

- People who are new to the viewer also have the first places in the set, before those who were shown before.
- An empty set has no rows, so it is tried again if the job runs again on the same day. M4-12 must treat it as "no set for today".
- When the 4 minutes are over, the job stops, and the next try makes the sets that are missing.
- Ages are counted on the day of the set, in Pakistan.
