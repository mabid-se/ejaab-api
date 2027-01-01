# M5-04: Accept, reject, withdraw

Status: implemented

## Goal

The candidate accepts or rejects an invitation, and the sender can withdraw it. Accepting makes a connection (DEC-046, DEC-057).

## Non-goals

- What the rejected person can still find: M5-05. Ending a connection: M5-08. The phone number: M5-12. The chat: M6.

## Acceptance criteria

- **AC-1:** Given Hafsa accepts Ali's invitation, then they are connected, both see each other in their connections, and Ali gets a general notification. If Farhan sent it, he gets one too.
- **AC-2 (AC-ROL-001):** Given Farhan opens an invitation to Ali, then he can't accept or reject it, and is told that only the candidate can.
- **AC-3 (AC-PRV-001):** Given they are connected, then each sees what the other shows to accepted connections: those answers and photos, the surname, and clear photos. What is for "Selected users" or "Only me" stays hidden.
- **AC-4:** Given Hafsa rejects it, then it leaves her list. Ali gets no notification.
- **AC-5:** Given Ali, or Farhan with the permission, withdraws it, then Hafsa no longer sees it, and it leaves the sent list.
- **AC-6:** Given it was already answered, withdrawn or closed, then no other answer is possible, also when two arrive at the same moment.
- **AC-7:** Given Ali sent Hafsa two invitations in the last 30 days, also if he withdrew them, then he can't send her a third, and `canInvite` is false. He can again when the older one was sent more than 30 days ago.
- **AC-8 (FR-PRV-041):** Given Ali has a wali, or a representative who may read his chats, then Hafsa is told before she accepts, and also on his profile. She sees only which kind, not the name.
- **AC-9:** Given they are connected, then neither can invite the other, `relation` is `connected`, and neither is in the other's recommendations.
- **AC-10:** Given Hafsa opens an invitation that isn't hers, then she gets `404`.

## Affected modules

`internal/invitations`, `internal/matching`, `internal/profiles` (`MaySee`), `internal/notify`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `POST /api/v1/invitations/{id}/accept` | `200` a connection |
| `POST /api/v1/invitations/{id}/reject` | `204` |
| `POST /api/v1/invitations/{id}/withdraw` | `204` |
| `GET /api/v1/connections?page=1` | `200` `{ "data": [connection], "meta" }`, newest first, 20 to a page |

- A connection is `{ "id", "candidate": card, "connectedAt" }`.
- Received invitations and profiles get `chatReaders`: a list with `wali`, `representative`, both or nothing.
- `relation` can now be `connected`.
- New notification `invitation_accepted`: "An invitation was accepted."

## Data and transaction behaviour

- New table `connections`: the two candidates, the invitation, start and end time. A pair has one open connection at most. M6 hangs the chat on it.
- Answering locks the invitation, so only the first answer counts (AC-6).
- `MaySee` also gets whether the viewer is connected. It stays the only place with this rule.

## Authorization behaviour

Accept and reject: only the candidate who received it, and verified. Withdraw: the sender's side, with `send_invitations` for a representative. Connections: as the lists of M5-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2 | `403` | "Only the candidate can answer an invitation." |
| AC-6 | `409` | "This invitation can no longer be changed." |
| AC-7 | `409` | "You can invite the same person twice in 30 days. Please try again later." |
| AC-10 | `404` | "Invitation not found." |
| The other person is not available, or the invitation is `unavailable` | `404` | "This profile is no longer available to you." |

## Observability behaviour

Log the cause of a `500`. Never log who answered whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1, AC-2, AC-4 to AC-7, AC-10 | HTTP with the local database; AC-6 sends two together | `internal/invitations` |
| AC-3, AC-8, AC-9 | HTTP, every level for a connected viewer | `internal/matching` |
| Real use | Owner, with two accounts, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-4 to AC-7, AC-10 | `404`, no such endpoint | pass |
| AC-3 | No surname, and answers for accepted connections were empty | pass, for all 29 answers and the photos |
| AC-8 | `chatReaders` was missing | pass |
| AC-9 | Relation `none`, and still recommended | pass |

Decided while building:

- Inviting a connected person gives `409` "You are already connected with this person."
- A representative who sent the invitation but has no access any more is not told that it was accepted.
- Whether the other person is available is checked before the status, so the status tells nothing about someone who is not.
- "Twice in 30 days" is a fixed rule in the code, not a setting, because no setting was approved for it.
- The view `connected_candidates` has every open connection from both sides. M5-08 only fills `ended_at`.

Decided by the owner on 2026-12-31: Only the candidate accepts or rejects. A representative with the permission can withdraw. The other side is told about every kind of representative who can read the chats, not only a wali. At most two invitations to the same person in 30 days.
