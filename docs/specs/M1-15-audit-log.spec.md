# M1-15: Audit log

Status: implemented

## Goal

Every admin action is recorded, and the right admins can search the record in the dashboard (`ADMIN_DASHBOARD.md` §3.9, DEC-105).

## Non-goals

- Actions that don't exist yet, such as bans or viewing an ID document. Each later slice records its own, using the function built here.
- Actions before this slice, logouts, failed logins, exporting, and deleting old entries. Entries are kept.

## Acceptance criteria

Sana is a Super Admin. Omar is a Moderator.

- **AC-1:** Given Sana adds, removes or changes the role of an admin, when it succeeds, then one entry shows who did it, when, the action, whose account, and the old and new role.
- **AC-2:** Given Sana's change is refused or fails, when she looks at the log, then there is no entry for it.
- **AC-3:** Given an entry can't be saved, when Sana changes a role, then the role does not change either.
- **AC-4:** Given Omar finishes both login steps, when Sana opens the log, then she sees his login.
- **AC-5:** Given there are 60 entries, when Sana opens the log, then she sees the newest 50 first, and the other 10 on page 2.
- **AC-6:** Given Sana filters by admin, action or dates, alone or together, when she searches, then only matching entries are shown, and the total counts only those.
- **AC-7:** Given Omar was removed, when Sana opens the log, then his old entries still show his email.
- **AC-8:** Given a filter or page is badly written, when Sana searches, then it is refused and the wrong field is named.
- **AC-9:** Given an admin is not a Super Admin or Admin, when they open the log, then they get `403`.

## Affected modules

- `internal/admin`: the function that records, the list, one new permission, and records added to the login and the M1-16 endpoints.
- One new migration, `internal/db` regenerated, `openapi.yaml`. No new dependency.

## API contract

`GET /api/v1/admin/audit-log`, with the header `Authorization: Bearer <admin token>`.

| Query (all optional) | Meaning                                                              |
| -------------------- | -------------------------------------------------------------------- |
| `page`               | From 1. Each page has 50 entries                                     |
| `adminId`            | Who did it                                                           |
| `action`             | `logged_in`, `admin_added`, `admin_role_changed` or `admin_removed`  |
| `from`, `to`         | `YYYY-MM-DD` in UTC. Both days are included                          |

Success: `200` `{ "data": [entry], "meta": { "page", "pageSize", "total" } }`. An entry is `{ "id", "createdAt", "admin": { "id", "email" }, "action", "target", "oldValue", "newValue" }`. The last three can be `null`. For these actions, `target` is the email of the changed admin.

`GET /api/v1/admin/me` can now also return the permission `view_audit_log`.

## Data and transaction behaviour

- New table `audit_log`: ID, admin, action, target, old value, new value, time. Indexed by time and by admin.
- An entry is saved in the same transaction as its action, so there is never one without the other.
- The API has no way to change or delete an entry.

## Authorization behaviour

New permission `view_audit_log` for Super Admin and Admin. The table in `ADMIN_DASHBOARD.md` §2 has no row for this, so the owner adds one to the master.

## Error behaviour

| Case          | Status | Message                                   |
| ------------- | ------ | ----------------------------------------- |
| AC-8          | `400`  | Names the field in `errors`               |
| Not logged in | `401`  | "Please log in again."                    |
| AC-9          | `403`  | "You do not have permission to do this."  |
| Database down | `500`  | "Something went wrong. Please try again." |

## Observability behaviour

Log the cause of a `500`. Entries go to the database only, never to the server log, because they hold email addresses.

## Test evidence

| Criterion    | Test                                       | Where                          |
| ------------ | ------------------------------------------ | ------------------------------ |
| AC-1 to AC-9 | HTTP with the local database               | `internal/admin/audit_test.go` |
| Real use     | Owner changes a role and sees the entry    | By hand                        |

Results on 2026-12-27. Each test was seen failing first, then passing, except where noted:

| Criterion     | Failed with                                                                       | Now         |
| ------------- | --------------------------------------------------------------------------------- | ----------- |
| AC-1, AC-9    | `404`                                                                             | pass        |
| AC-2          | Passed at once. Failed when the entry was saved before the checks on purpose      | pass        |
| AC-3          | Passed at once. Failed when the entry was saved outside the transaction on purpose | pass        |
| AC-4          | No entry                                                                          | pass        |
| AC-5          | All 60 on one page                                                                | pass        |
| AC-6          | Filters were ignored                                                              | pass        |
| AC-7          | Passed at once. Failed when removed admins were left out on purpose               | pass        |
| AC-8          | `200` for a bad filter                                                            | pass        |
| Database down | Passed at once                                                                    | pass        |
| Real use      | Owner, on `ejaab-dev`                                                             | not yet run |

Choices made while building: saving the role an admin already has adds no entry, like AC-5 of M1-18, and an empty filter (`?action=`) counts as no filter.
