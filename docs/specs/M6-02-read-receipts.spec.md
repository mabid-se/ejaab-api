# M6-02: Read receipts

Status: implemented

## Goal

The sender sees when a message was delivered and read, unless someone switched that off (DEC-063, DEC-064).

## Non-goals

- Showing that a representative or wali has read a message.

## Acceptance criteria

- **AC-1:** Given Ali sends a message and Hafsa's phone receives it, then he sees "delivered". When she opens it, he sees "read". Both appear at once if he is online.
- **AC-2:** Given Hafsa's representative or wali opens it, then it is not "read": only Hafsa counts.
- **AC-3 (FR-CHT-042):** Given Hafsa switches read receipts off, then Ali no longer sees "read", and she no longer sees when he has read hers. Older messages follow too.
- **AC-4:** Given they are off, then "delivered" still works.
- **AC-5:** Given she switches them on again, then both see "read" again.
- **AC-6:** Given Hafsa opens the newest message, then all earlier ones are read too.
- **AC-7:** Given Hafsa reads on one phone, then her unread number is also 0 on her other phone. Farhan has his own unread number.
- **AC-8:** Given Ali has never chosen, then they are on.

## Affected modules

`internal/chat`, `internal/profiles` (the privacy section), one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/chats/{id}/read` | `{ "messageId" }`, the newest one on the screen | `204` |
| `PUT /api/v1/profile/privacy/chat` | `{ "readReceipts": true }` | `204` |

- A message from the user's own side gets `receipt`: `sent`, `delivered` or `read`. Others have `null`.
- `GET /api/v1/profile/privacy` gets `chat`.
- New live event `receipts`, with `messageId` and `receipt`: the user's own messages up to this one are now delivered or read.

## Data and transaction behaviour

- New table `chat_members`: for each chat and account, the last delivered and last read message, each with a time. They only move forward.
- "When was this message opened" is needed in M6-07, so `messages` gets the time at which the other candidate opened it.
- "Delivered" means: sent over the live connection, or loaded by the app. A push alone doesn't count.

## Authorization behaviour

Marking as read: everyone who may read the chat, for themselves. The switch: only the candidate. It counts for the whole side, so Farhan sees what Ali sees.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| The message is not in this chat | `404` | "Message not found." |
| A representative changes the switch | `403` | "Only the candidate can change this." |

## Observability behaviour

Log the cause of a `500`. Never log who read what.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP and WebSockets, all four combinations of the switch | `internal/chat` |
| Real use | Owner, with two phones, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-7 | `501`, and messages had no `receipt` | pass |
| AC-8 | `chat` was missing in the privacy settings | pass |

- "Delivered" follows AC-2: only the candidate's own phone counts, not a representative's.
- Loading the list of chats also delivers, because each chat has its last message.
- When an account reads, its own phones get `chat_changed`, so the unread number is right on all of them (AC-7).
- After the switch changes, the other side sees it the next time the app loads the messages. There is no live event for it.

Decided by the owner on 2027-01-01: Only the candidate counts for "read", not a representative or wali.
