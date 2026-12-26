# M1-18: Settings screen

Status: implemented

## Goal

Super Admins and Admins can see and change platform settings from the dashboard, and every change is in the audit log (`ADMIN_DASHBOARD.md` §3.7, BR-024). This is the API part; the screen is in `ejaab-admin`.

## Non-goals

- New settings. Only open markets exists today. Invitation limits, periods and the rest appear in this list when the slice that uses them adds them (agreed in M1-17), so AC-ADM-004 is tested in M5-02.
- Adding or deleting a setting from the dashboard.
- Changing people who already registered: closing a country only stops new choices of that country.

## Acceptance criteria

Sana is an Admin. Omar is a Moderator.

- **AC-1:** Given Sana is logged in, when she opens the settings, then she sees each setting's key, value and last change time.
- **AC-2:** Given only Pakistan is open, when Sana saves `PK,GB`, then a user in the UK can choose their country at once, without a restart.
- **AC-3:** Given Sana changed a setting, when she opens the audit log, then she sees who changed it, when, and the old and new value.
- **AC-4:** Given the new value is empty or badly written (`Pakistan`, `pk`, `PK,,GB`), when Sana saves, then it is refused and nothing changes.
- **AC-5:** Given Sana saves the value that is already there, then it succeeds and adds no audit entry.
- **AC-6:** Given two admins change the same setting at the same moment, then both changes are in the audit log, and the old value of the second is the new value of the first.
- **AC-7:** Given a setting does not exist, when Sana changes it, then she gets `404`.
- **AC-8:** Given Omar's role lacks the permission, when he opens or changes settings, then he gets `403` and nothing changes.

## Affected modules

- `internal/settings`: the check of a new value, next to the code that reads it. `internal/admin`: two handlers.
- `openapi.yaml` and `internal/db` regenerated. The audit log filter also accepts `setting_changed`.
- No migration and no new dependency.

## API contract

Both need the header `Authorization: Bearer <admin token>`. A `setting` is `{ "key", "value", "updatedAt" }`.

| Method and path                    | Request       | Success                         |
| ---------------------------------- | ------------- | ------------------------------- |
| `GET /api/v1/admin/settings`       | none          | `200` `{ "data": [setting], "meta" }` |
| `PUT /api/v1/admin/settings/{key}` | `{ "value" }` | `200` setting                   |

`value` is always text. For `open_markets` it is two-letter country codes in capitals, separated by commas, with at least one. The dashboard should offer a list of country names, because the API checks only the format: `UK` would be accepted, although the right code is `GB`.

## Data and transaction behaviour

The new value and its audit entry are saved in one transaction, which locks the setting first (AC-6). In the audit entry, `target` is the setting's key.

## Authorization behaviour

Both endpoints need `manage_settings`: Super Admin and Admin.

## Error behaviour

| Case          | Status | Message                                                                  |
| ------------- | ------ | ------------------------------------------------------------------------ |
| AC-4          | `400`  | Field `value`: "Please enter at least one country code, such as PK,GB."  |
| Not logged in | `401`  | "Please log in again."                                                   |
| AC-8          | `403`  | "You do not have permission to do this."                                 |
| AC-7          | `404`  | "Setting not found."                                                     |
| Database down | `500`  | "Something went wrong. Please try again."                                |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion    | Test                                             | Where                             |
| ------------ | ------------------------------------------------ | --------------------------------- |
| AC-1 to AC-8 | HTTP with the local database; AC-6 sends both together | `internal/admin/settings_test.go` |
| Real use     | Owner adds and removes a country on `ejaab-dev`  | By hand                           |

Results on 2026-12-27. Each test was seen failing first, then passing, except where noted:

| Criterion              | Failed with                                                        | Now         |
| ---------------------- | ------------------------------------------------------------------ | ----------- |
| AC-1, AC-2             | `404`                                                              | pass        |
| AC-3                   | The audit log did not know `setting_changed`                       | pass        |
| AC-4                   | `200`, and the bad value was saved                                 | pass        |
| AC-5                   | A new change time                                                  | pass        |
| AC-6                   | No entries. Also failed when the lock was removed on purpose       | pass        |
| AC-7                   | `500`                                                              | pass        |
| AC-8                   | Passed at once. Failed when the permission was removed on purpose  | pass        |
| Entry can't be saved   | `200`, and the setting changed                                     | pass        |
| Settings can't be read | Passed at once                                                     | pass        |
| Real use               | Owner, on `ejaab-dev`                                              | not yet run |
