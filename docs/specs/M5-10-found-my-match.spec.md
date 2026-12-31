# M5-10: Found my match

Status: implemented

## Goal

A candidate says that they found their match. Their profile is hidden and open invitations close. They can say that it happened on Ejaab, and agree to be contacted about their story (DEC-059).

## Non-goals

- Publishing a story, a screen for admins, or saying who the match is.
- Closing the account: M7.

## Acceptance criteria

- **AC-1 (AC-INV-008):** Given Bilal's invitation to Laiba is pending, when she marks "Found my match", then it is `closed`, his app shows "This candidate is no longer looking", and nobody new finds her.
- **AC-2:** Given her own invitation to Usman is pending, then it is closed too, and he sees the same message.
- **AC-3:** Given she looks at her own lists, then the closed invitations are gone.
- **AC-4:** Given she is connected with someone, then that connection stays, and they can still open her profile.
- **AC-5:** Given she says nothing about where they met, then it still works.
- **AC-6:** Given she says that they met on Ejaab and agrees to be contacted, then both are saved with the time. She can take the consent back at any time.
- **AC-7:** Given she agrees to be contacted, but not that they met on Ejaab, then it is refused.
- **AC-8:** Given it didn't work out and she shows her profile again (M5-09), then she is found again and the consent ends. Closed invitations stay closed, but both sides can invite again, and they don't count for the two in 30 days (M5-04).
- **AC-9:** Given Bilal opens her old link, then he gets the usual "no longer available" message.

## Affected modules

`internal/profiles`, `internal/invitations`, one migration, `openapi.yaml`. No new dependency.

## API contract

- `PUT /api/v1/profile/found-match` with `{ "metOnEjaab": true, false or null, "storyConsent": false }`. Success: `204`. Sending it again changes the two answers.
- `GET /api/v1/profile/privacy` gets `foundMatch`: `{ "metOnEjaab", "storyConsent" }`, or `null`.
- A `closed` invitation has no card. It is in the sent list of the sender and the received list of the recipient, but never in the list of the person who found their match.
- The app shows this text next to the consent: "Ejaab may contact me about sharing our story. Nothing is published without asking me again."

## Data and transaction behaviour

- New table `found_matches`: candidate, the two answers, when, when the consent was given and taken back, and when she came back. Rows are never deleted, so we can count matches (DEC-130).
- Hiding the profile and closing the invitations happen in one transaction. An invitation that is sent at the same moment is closed or refused.

## Authorization behaviour

Only the candidate.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `400` | Field `storyConsent`: "This is only possible if you met on Ejaab." |
| A representative tries | `403` | "Only the candidate can change this." |

Everything else is as in M2-11.

## Observability behaviour

Log the cause of a `500`. Never log who found a match.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database; also an invitation sent at the same moment | `internal/invitations` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First | Now |
| --- | --- | --- |
| AC-1 to AC-9 | failed, because the endpoint did not exist | pass |

Built like this, where the spec left it open: hiding the profile instead of showing it (M5-09) also ends the match and the consent. A closed invitation stays in the list of the other side, also after the candidate comes back.

Decided by the owner on 2026-12-31: The candidate can come back. Invitations in both directions close. The consent only allows us to contact them, with the text above.
