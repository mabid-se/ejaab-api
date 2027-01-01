# M6-04: Sender labels

Status: implemented

## Goal

A representative with the permission reads and writes in the candidate's chats, always under their own name (DEC-046, FR-CHT-003).

## Non-goals

- A wali: M6-09. Adjusting permissions: M2-20, already built.

## Acceptance criteria

- **AC-1 (AC-ROL-002):** Given Farhan writes in Ali's chat with Hafsa, then she sees "Farhan", without his surname as in M5-01, and his relationship on the message, not Ali's name.
- **AC-2:** Given Ali opens the chat, then he sees the same label on Farhan's messages, with the full name.
- **AC-3:** Given Ali writes himself, then the message has no label.
- **AC-4:** Given the app tries to send a message in Ali's name from Farhan's login, then that is not possible: the sender comes from the login.
- **AC-5 (DEC-049):** Given Farhan has not verified his own ID, or Ali is not verified, then Farhan can't read or write.
- **AC-6:** Given Farhan may read but not write, then sending is refused. An Assistant can't open the chats at all.
- **AC-7 (AC-ROL-003):** Given Ali removes Farhan, then he gets no further message, also on a live connection that is still open. His old messages keep his name.
- **AC-8:** Given Farhan gets access, then he can also read the messages from before.
- **AC-9:** Given Ali changes who may read his chats, then Hafsa sees in the chat which kinds of people read along, without names.

## Affected modules

`internal/chat`, `openapi.yaml`. No migration and no new dependency.

## API contract

- A message gets `sentBy`: `{ "name", "relationship" }`, or `null` for the candidate. It is the `InvitationSender` of M5-01.
- A message gets `sentByMe`. For Farhan, Ali's messages have `mine: true` and `sentByMe: false`.
- A chat gets `chatReaders` of the other side, as in M5-04, and `canSend`.

## Data and transaction behaviour

Nothing new is stored: each message already has its sender's account. The permission is read from the database for every request and every live event.

## Authorization behaviour

| | Read | Send |
| --- | --- | --- |
| Candidate | always | verified |
| Representative | `read_conversations`, both verified | also `send_messages` |

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-5 | `403` | The shared answer `NotVerified` |
| AC-6 | `403` | "You do not have permission to do this." |

## Observability behaviour

As in M6-01.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP and WebSockets, a table of roles and permissions | `internal/chat` |
| Real use | Owner, with a representative's login, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-5, AC-7, AC-8 | `403`, a representative could not open a chat | pass |
| AC-6 | `403` for everyone, also for who may read | pass |
| AC-9 | `chatReaders` was missing | pass |

A representative who may read the chats but not browse gets `candidate: null`, because they can't open the profile either.

Decided by the owner on 2027-01-01: Someone who gets access can read all earlier messages. The other side sees in the chat that someone reads along, but gets no notification.
