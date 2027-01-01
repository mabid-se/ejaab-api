# M5-12: Phone number visibility

Status: implemented

## Goal

A Private number is shown only to accepted connections, and an Open one also to verified users who may invite the candidate (DEC-175, DEC-085).

## Non-goals

- A limit on how many numbers someone sees: M14 (DEC-117).
- Calling or opening WhatsApp: that is the app.

## Acceptance criteria

- **AC-1 (AC-PRV-006):** Given Fatima's number is Private and she invited Ali, then he doesn't see it while the invitation is pending, and sees it after he accepts.
- **AC-2:** Given they are connected, then it doesn't matter who invited whom.
- **AC-3 (AC-PRV-007):** Given Hafsa's number is Open and Ali is not verified, then he doesn't see it. Once he is verified and passes her invitation setting, he does.
- **AC-4 (AC-MAT-006):** Given her number is Open with the default invitation setting, and Ali fails her Mandatory preference, then he opens her profile without the number.
- **AC-5:** Given a number is not shown, then the answer is the same as when she has no number.
- **AC-6:** Given the number was not verified with WhatsApp (M2-25), then it is shown with `verified: false`, so the app can say "Not verified".
- **AC-7:** Given the connection ended, then a Private number is hidden again from the next request.
- **AC-8:** Given search, recommendations, lists or invitations, then a card never has a number.
- **AC-9:** Given Farhan may browse for Ali, then he sees the same as Ali.

## Affected modules

`internal/matching`, `openapi.yaml`. No migration and no new dependency.

## API contract

`GET /api/v1/candidates/{id}` gets `phone`: `{ "number", "verified" }`, or `null`.

## Data and transaction behaviour

Read only. The check for an Open number is the one of M5-01, so inviting and seeing the number never disagree. Only her setting and preferences count here: "invited twice already" or "my own profile is not live" don't hide the number.

## Authorization behaviour

As for opening a profile (M4-04).

## Error behaviour

Not applicable: nobody is told that there is a number they can't see.

## Observability behaviour

Never log a phone number, or who saw it.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database, a table of settings and viewers | `internal/matching` |
| Real use | Owner, with two accounts, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First | Now |
| --- | --- | --- |
| AC-1 to AC-7, AC-9 | failed, because the profile had no `phone` | pass |
| AC-8 | passed from the start: it only guards that cards stay without a number | pass |

Built like this, where the spec left it open: a connected person sees an Open number too, also when they fail the candidate's Mandatory preferences. The lists of invitations and connections are tested in `internal/invitations`.
