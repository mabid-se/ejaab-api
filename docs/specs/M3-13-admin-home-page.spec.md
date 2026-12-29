# M3-13: Admin home page

Status: implemented

## Goal

An admin sees at once how much work is waiting (`ADMIN_DASHBOARD.md` §3.1).

## Non-goals

- Reports and appeals: M7 adds them.
- Charts and totals of users: later (RM-011).

## Acceptance criteria

- **AC-1:** Given 3 identity checks and 2 profiles are waiting, when Sana, a Super Admin, opens the home page, then she sees 3 and 2.
- **AC-2:** Given Bilal is a Verification Officer, then he sees only the identity count. Omar, a Moderator, sees only the profile and edit counts.
- **AC-3:** Given a Support user opens it, then they see no counts and no error.
- **AC-4:** Given a submitted profile whose identity is not verified yet, then it is not counted as a waiting profile, because it is not in that queue.
- **AC-5:** Given a waiting item is decided, then the next request has the new count.
- **AC-6:** Given a count and its queue are opened together, then the numbers are the same.

## Affected modules

`internal/admin`, `openapi.yaml`. No migration and no new dependency.

## API contract

`GET /api/v1/admin/home` answers `200` `{ "identityChecks": 3, "profileReviews": 2, "editReviews": 0 }`.

- A count is `null` when the admin may not open that queue.
- `profileReviews` counts new profiles. `editReviews` counts everything else in that queue: main photos (M3-10), and photos and texts (M3-07).

## Data and transaction behaviour

The numbers are counted at every request with the same conditions as the queues (AC-6). Nothing is stored.

## Authorization behaviour

Every logged-in admin. `identityChecks` needs `review_identity`, the other two need `review_profiles`.

## Error behaviour

Only the usual `401` and `500`.

## Observability behaviour

Nothing new. Opening the home page is not in the audit log, because it shows no person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6 | HTTP with the local database, for every role | `internal/admin` |
| Real use | Owner, from `ejaab-admin` | By hand |

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-4, AC-5 | `404`: the endpoint did not exist | pass |
| AC-2, AC-3 | Every role saw every count | pass |
| AC-6 | `editReviews` was always 0 | pass |
| Real use | Owner, from `ejaab-admin` | not yet run |
