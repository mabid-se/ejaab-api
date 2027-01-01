# M5-09: Hide my profile

Status: implemented

## Goal

A candidate hides their profile from everyone new, and shows it again when they want (DEC-061).

## Non-goals

- Deactivating the account, which also pauses chats: M7-07.

## Acceptance criteria

- **AC-1:** Given Hafsa hides her profile, then nobody new finds or opens it, and she is not in any recommendations.
- **AC-2:** Given she is connected with Ali, then he still opens her profile, and they stay connected.
- **AC-3:** Given Bilal's invitation to her is pending, then he sees it as `unavailable`. She still sees it and can accept it, and then they are connected as usual.
- **AC-4:** Given her own invitation to Usman is pending, then he doesn't see it while she is hidden.
- **AC-5:** Given she shows her profile again, then everything is as before, without a new review.
- **AC-6:** Given she is hidden, then she can still search, but can't send invitations (M5-01) and gets no recommendations (M4-11).
- **AC-7:** Given her ID expired or a moderator has not approved her profile, then showing it doesn't make it live.
- **AC-8:** Given she opens her privacy settings, then she sees whether she is hidden.

## Affected modules

`internal/profiles`, `internal/matching`, one migration, `openapi.yaml`. No new dependency.

## API contract

- `PUT /api/v1/profile/privacy/visibility` with `{ "visibility": "hidden" }` or `"discoverable"`. Success: `204`, also if nothing changes.
- `GET /api/v1/profile/privacy` gets `profileVisibility`: `discoverable`, `hidden` or `found_match` (M5-10).

## Data and transaction behaviour

- The column `profile_visibility` exists since M4-02.
- The view `viewable_candidates` (M4-04) now also lets connected people open a profile that is `hidden` or `found_match`. It must still be verified, approved and not deleted, and blocks still count.
- The time for reminders and expiry of invitations goes on.

## Authorization behaviour

Only the candidate, as with the other privacy settings. Representatives get `403`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Unknown value | `400` | Field `visibility`: "Please choose one of the options." |

Everything else is as in M2-11.

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-6 | HTTP with the local database | `internal/invitations`, `internal/matching` |
| AC-5, AC-7, AC-8 | HTTP | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First | Now |
| --- | --- | --- |
| AC-1, AC-4 to AC-8 | could not run, because the endpoint did not exist | pass |
| AC-2, AC-3 | failed with the endpoint: a connected person could not open a hidden profile | pass, after the change of `viewable_candidates` |

Decided by the owner on 2026-12-31: While the profile is hidden, received invitations can still be accepted, and sent ones are not shown.
