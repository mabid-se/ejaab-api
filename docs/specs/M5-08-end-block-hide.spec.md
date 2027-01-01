# M5-08: End, block, hide

Status: implemented

## Goal

A candidate ends a connection, blocks someone, or hides from one person (DEC-016, DEC-057).

## Non-goals

- What happens in the chat: M6. Reporting: M7. Hiding from everybody: M5-09.

## Acceptance criteria

- **AC-1 (AC-INV-006, first part):** Given Hafsa ends her connection with Ali, then it is over for both, Ali no longer finds her, she still finds him, and he is not told.
- **AC-2:** Given it ended, then neither sees what the other shows only to connections.
- **AC-3:** Given she invites Ali later, then it works as after a rejection (M5-05), and an old connection never comes back by itself.
- **AC-4 (AC-PRV-004):** Given Sara blocks Bilal, then neither finds, opens or invites the other, and he sees the same "no longer available" message as Ali does with Shanza.
- **AC-5:** Given she blocks someone she is connected with, then the connection ends too.
- **AC-6:** Given she blocks someone or hides from him while an invitation is pending, then his invitation counts as rejected and hers as withdrawn.
- **AC-7:** Given she unblocks Bilal, then the block no longer counts, but an ended connection or rejection stays.
- **AC-8:** Given Hafsa hides from Ali, then he doesn't find her, and she still finds him. She can undo it.
- **AC-9:** Given they are connected, then hiding from him is refused: she ends the connection instead.
- **AC-10:** Given Ali ended the connection or rejected her, so that she can't open his profile, then she can still block him. She can block everyone with whom she ever had an invitation.
- **AC-11:** Given she opens her blocked people, or the people she hides from, then she sees their first names and can undo each one.

## Affected modules

`internal/invitations`, `openapi.yaml`. No migration and no new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `POST /api/v1/connections/{id}/end` | `204`, also if it already ended |
| `PUT` and `DELETE /api/v1/candidates/{id}/block` | `204`, also if nothing changes |
| `PUT` and `DELETE /api/v1/candidates/{id}/hide` | `204`, also if nothing changes |
| `GET /api/v1/blocked` | `200` `{ "data": [{ "id", "firstName", "at" }], "meta" }`, 20 to a page |
| `GET /api/v1/hidden-from` | The same |

## Data and transaction behaviour

Rows in `relationship_events`, as in M4-02. The block or hide, the end of the connection and the answers to pending invitations are saved in one transaction. Blocking and accepting at the same moment wait for each other, so a blocked person is never connected.

## Authorization behaviour

Only the candidate. It works without verification, because safety must not depend on a valid ID.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| A representative tries | `403` | "Only the candidate can change this." |
| Connection of someone else | `404` | "Connection not found." |
| AC-9 | `409` | "You are connected. Please end the connection first." |
| Someone she can't open and never had an invitation with | `404` | "This profile is no longer available to you." |

## Observability behaviour

Log the cause of a `500`. Never log who blocked, hid from or left whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-11 | HTTP with the local database; also a block and an accept together | `internal/invitations` |
| Real use | Owner, with two accounts, from `ejaab-mobile` | By hand |

Results (2027-01-01). Every test failed first, because the endpoints did not exist:

| Criterion | Now |
| --- | --- |
| AC-1 to AC-3 | pass |
| AC-4 to AC-10 | pass, also a block, an accept and an invitation at the same moment, 10 times |
| AC-11 | pass |
| Real use | not yet run |

Decided while building:

- A pending invitation that counts as rejected (AC-6) is a real rejection, as in M5-05. So after she unblocks him or shows herself again, he still doesn't find her until she invites him. He sees his invitation as `unavailable`, as for a hidden profile.
- When the other person already ended the connection, ending it again saves nothing.
- Hiding follows the same rule as blocking (AC-10): it also works for everyone with whom she ever had an invitation.
- The two lists also show people who are not available now, so she can undo it, but nobody who deleted their profile.

Decided by the owner on 2026-12-31: Only the candidate ends, blocks and hides.
