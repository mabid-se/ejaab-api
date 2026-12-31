# M5-01: Send an invitation

Status: implemented

## Goal

A verified user invites someone, if that person's "Who can send me invitations" setting allows it (DEC-053). Both sides see their invitations.

## Non-goals

- Daily limit: M5-02. Note: M5-03. Answering and withdrawing: M5-04. Reminders and expiry: M5-06, M5-07.

## Acceptance criteria

- **AC-1:** Given Ali may invite Hafsa, when he does, then it is `pending`, it is in his sent list and her received list, and she gets a general notification without a name.
- **AC-2 (AC-MAT-001, AC-MAT-007):** Given Hafsa has the default setting and Ali fails one of her Mandatory preferences, then he still finds her, but `canInvite` is false, and sending gives a message that never says why.
- **AC-3 (AC-MAT-002):** Given she changes to "Anyone verified", then he can invite her.
- **AC-4:** Given Hafsa fails one of Ali's own Mandatory preferences, then he can still invite her.
- **AC-5 (AC-ROL-008):** Given Farhan, or Ali himself, is not verified, then sending is refused and he is asked to verify.
- **AC-6:** Given Farhan may send invitations and invites Hafsa for Ali, then Ali sees Farhan's name, and Hafsa sees Farhan's first name and relationship, such as "brother". She never sees his surname, because Ali may hide it.
- **AC-7:** Given Ali's own profile is not live (not approved, hidden, or "Found my match"), then he can't send.
- **AC-8:** Given an invitation between them is pending, then neither can send another one, also when both send at the same moment.
- **AC-9:** Given Hafsa's profile is not available to Ali any more, then his sent list shows that invitation as `unavailable`, without a card and without the reason. If she is available again, it is `pending` again.
- **AC-10:** Given a card or profile, then `relation` says `none`, `invited` or `invitation_received`. Search still shows invited people; recommendations and close matches leave them out while it is pending.

## Affected modules

New folder `internal/invitations`; `internal/matching`, `internal/notify`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/invitations` | `{ "candidateId" }` | `201` a sent invitation |
| `GET /api/v1/invitations/sent` | `?page=1` | `200` `{ "data": [sent invitation], "meta" }` |
| `GET /api/v1/invitations/received` | `?page=1` | `200` `{ "data": [received invitation], "meta" }` |

- Both lists: newest first, 20 to a page. An invitation is `{ "id", "status", "candidate": card or null, "sentBy", "sentAt" }`.
- `sentBy` is `null` for the candidate, or `{ "name", "relationship" }`.
- Normal cards and profiles get `relation`. Profiles also get `canInvite`: whether sending would work, apart from the daily limit and a representative's permission.
- New notification `invitation_received`: "You have a new invitation."

## Data and transaction behaviour

- New table `invitations`: sender, recipient, which account sent it, status, sent and answered times. Statuses: `pending`, `accepted`, `rejected`, `withdrawn`, `expired`, `closed`.
- The database allows one pending invitation per pair, in either direction.
- The check uses hidden answers too (DEC-201), with the function of M4-05. It counts when sending: a later change of preferences doesn't touch a pending invitation.
- The received list leaves out a sender who is not available now. They come back if the sender does.

## Authorization behaviour

Verified users. A representative needs `send_invitations`, also to read the lists.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Person not available | `404` | "This profile is no longer available to you." |
| AC-2 | `409` | "You can't send an invitation to this person." |
| AC-5 | `403` | As in M3-12 |
| AC-7 | `409` | "Your profile must be live before you can send invitations." |
| AC-8, already sent | `409` | "You have already invited this person." |
| AC-8, already received | `409` | "This person has already invited you." |
| No permission | `403` | "You do not have permission to do this." |

## Observability behaviour

Log the cause of a `500`. Never log who invited whom, or why it was refused.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database and a fake Expo; AC-8 sends two together | `internal/invitations` |
| AC-10 | HTTP | `internal/matching` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided by the owner on 2026-12-31: The sender's own profile must be live. A representative with the permission sends and sees the invitations. The other side sees the representative's first name and relationship. Invited people stay in search, but not in recommendations.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | No list and no invitation | pass |
| AC-2 to AC-4 | The invitation was sent, and `canInvite` was true (seen by switching the rule off) | pass |
| AC-5, AC-6 | Passed at once: the checks are shared with M4, and AC-6 came with the lists of AC-1 | pass |
| AC-7 | The invitation was sent | pass |
| AC-8 | `500` instead of `409` | pass |
| AC-9 | The card was still there | pass |
| AC-10 | No `relation` in a profile, and invited people were recommended | pass |

Decided while building:

- If the photo storage doesn't answer, `POST /api/v1/invitations` gives `503` and nothing is sent, so the user can try again. This answer is new in `openapi.yaml`.
- An ID that doesn't exist, or a missing one, gives the same `404` as a person who is not available.
- If the sender's own profile is not live, they read that first, whoever they invite.
- `canInvite` is also false while an invitation is pending between the two.
- The representative's name and relationship stay with the invitation after their access ended.
- Only the candidate is notified, not their representatives.
