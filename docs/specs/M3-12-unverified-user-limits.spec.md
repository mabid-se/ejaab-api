# M3-12: Limits for unverified users

Status: implemented

## Goal

One check decides who may send invitations, messages and images, and see full profiles. The app can explain what is still needed (DEC-012, DEC-054, DEC-179).

## Non-goals

- The invitations and messages themselves. M5 and M6 must put this check in front of each endpoint.
- The blurred cards that unverified users see: M4-03.
- What a representative's role allows: M2-20.

## Acceptance criteria

- **AC-1:** Given Hafsa is `verified`, then she passes the check.
- **AC-2:** Given Ali has any other status, also `pending` or `expired`, then he gets `403` and is told to verify.
- **AC-3 (AC-ROL-008):** Given Ali is verified but Farhan is not, when Farhan acts for him, then Farhan gets `403` and is told to verify himself.
- **AC-4:** Given Farhan is verified but Ali is not, then Farhan gets `403` and is told that Ali must verify first.
- **AC-5:** Given Ali changes his name and it waits (M3-10), then he still passes. (M3-10 is built later and tests this.)
- **AC-6:** Given any of them opens their account, then the app sees who still has to verify.
- **AC-7:** Given a status changes, then it counts from the next request.

## Affected modules

`internal/verification` (the check), `internal/accounts`, `openapi.yaml`. No migration and no new dependency.

## API contract

`GET /api/v1/account` gets `verificationNeeded`: a list with `candidate`, `representative`, both, or nothing. An empty list means that there is no limit. A representative without a candidate sees only their own part.

M5 and M6 use the shared answer `NotVerified` (`403`) in `openapi.yaml`.

## Data and transaction behaviour

Nothing is stored. The check reads the statuses on every request, so nothing can be out of date.

## Authorization behaviour

The check protects an endpoint in the same way as the login check. It looks only at identity, not at the profile approval, because that is a separate step.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-3 | `403` | "Please verify your identity first." |
| AC-4 | `403` | "The candidate must verify their identity first." |

## Observability behaviour

Nothing new.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-7 | The check in front of a small test endpoint, with every status | `internal/verification` |
| AC-6 | HTTP | `internal/accounts` |
| AC-5 | HTTP, in M3-10 | `internal/verification` |
| Real use | With the first invitation, in M5-01 | By hand |

Decided while building:

- M5 and M6 use it as `login.ForUser(verification.Required(pool, handler))`. The rule itself is `accounts.VerificationNeeded`, so the check and the app can never disagree.
- If neither is verified, the representative is told to verify themselves first.
- A user who has not chosen an account type gets `candidate`, because an empty list would mean "no limit".
- A representative who waits for the candidate's confirmation has no candidate yet.
- A verified representative without a candidate passes. The endpoint behind the check must still check the profile and the permission (M2-20).

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Passed at once: without the check, everyone passed | pass |
| AC-2, AC-3, AC-4, AC-7 | The endpoint answered 200 | pass |
| AC-6 | `verificationNeeded` was missing | pass |
| AC-5 | Tested in M3-10 | not yet run |
| Real use | With the first invitation, in M5-01 | not yet run |
