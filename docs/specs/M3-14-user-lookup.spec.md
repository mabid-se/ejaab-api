# M3-14: User lookup

Status: implemented

## Goal

An admin finds a user and sees their basic account information (`ADMIN_DASHBOARD.md` §3.6).

## Non-goals

- Changing anything. Reports and enforcement history: M7. Activity of a user: M7-06.
- The full profile: texts, photos, religion, preferences and phone number are not shown.

## Acceptance criteria

- **AC-1 (AC-ADM-001, AC-PRV-005):** Given a Support user searches for Hafsa's email, then they find her and see basic information, but no ID document, selfie, photo or chat.
- **AC-2:** Given they search for part of a name, first name and surname together, or part of an email, then everyone who matches is listed, 50 on a page, the newest first. Capitals make no difference.
- **AC-3:** Given they search for the ID of an account or candidate, such as one from the audit log, then they find exactly that user.
- **AC-4:** Given they open Ali, then they see his statuses and his representatives with role and relationship. For Farhan, they see his own verification status and the profile he manages, also when it is a draft.
- **AC-5:** Given they open a user, then the audit log says so. If that can't be saved, they see nothing. A search is not recorded.
- **AC-6:** Given an account is deleted, then it is still found, and marked as deleted.
- **AC-7:** Given the search has fewer than 3 characters, then it is refused, so nobody can page through everyone.
- **AC-8:** Given a name with `%` or `_` in the search, then these are normal characters.

## Affected modules

`internal/admin`, `openapi.yaml`. No migration and no new dependency. New audit action: `user_viewed`.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/admin/users?search=ali&page=1` | none | `200` `{ "data": [{ "id", "email", "type", "firstName", "lastName", "state" }], "meta" }` |
| `GET /api/v1/admin/users/{id}` | none | `200` with the fields below |

- Details: the same fields, plus `createdAt`, `country`, `candidate` and `representative`. One of the last two is filled in, or neither.
- `candidate`: `id`, `gender`, `age`, `city`, `verificationStatus`, `approvalStatus`, `discoverable`, and `representatives` with `accountId`, name, role, relationship and status.
- `representative`: `verificationStatus` and `candidate` (`id`, `accountId` or `null`, `firstName`, role, relationship).
- `state`: `active` or `deleted`. M7 adds more. `id` is the account's ID.

## Data and transaction behaviour

Nothing new is stored, except the audit entry. Its target is the account ID, never a name or email.

## Authorization behaviour

Needs `view_users`, which every role has. Age is shown, never the date of birth.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `search`: "Please enter at least 3 characters." |
| Unknown user | `404` | "User not found." |

## Observability behaviour

The request log already leaves out the address, so a search never ends up in it. Never log it elsewhere.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database, for every role | `internal/admin` |
| Real use | Owner, from `ejaab-admin` | By hand |

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | `404`: the endpoints did not exist | pass |
| AC-2, AC-3 | Only a part of the email was found | pass |
| AC-4 | `404`: the endpoint did not exist | pass |
| AC-5 | The user was shown without a record | pass |
| AC-6 | The state was always `active` | pass |
| AC-7 | Short searches were answered | pass |
| AC-8 | `%` and `_` matched everything | pass |
| Real use | Owner, from `ejaab-admin` | not yet run |

A draft that no candidate has joined is not a user, so it is found through its representative.

Decided by the owner on 2026-12-29: Support sees only what is listed above, and opening a user is logged.
