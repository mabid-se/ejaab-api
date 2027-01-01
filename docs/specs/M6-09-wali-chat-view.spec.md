# M6-09: Wali chat view

Status: implemented

## Goal

A wali reads the candidate's chats without writing in them, and the other side knows it (DEC-032, DEC-036).

## Non-goals

- Giving or taking the role: M2-20. Telling the other side before they accept: M5-04. Both are built.
- Telling the other side the wali's name.

## Acceptance criteria

- **AC-1 (FR-CHT-050):** Given Hafsa made her brother Usman her wali and he verified his ID, then he opens her chats and gets new messages live.
- **AC-2:** Given he tries to write, edit or show that he is typing, then it is refused or ignored.
- **AC-3:** Given he reads a message, then Ali doesn't see "read", and nobody sees Usman online.
- **AC-4 (FR-CHT-051):** Given Ali invited her before she had a wali, then he sees it in the chat as soon as she has one: `chatReaders` has `wali`. He gets no notification.
- **AC-5:** Given he has not verified his ID, then he can't read, and `chatReaders` follows the rule of M5-04.
- **AC-6:** Given Hafsa takes the role away, then his next request fails, his live events stop, and Ali's chat no longer shows a wali.
- **AC-7:** Given Ali is a man, then he can have a wali in the same way.
- **AC-8:** Given Usman opens the list, then he sees only Hafsa's chats, all with `canSend: false`.

## Affected modules

`internal/chat`, `internal/accounts` (calls the live event), `openapi.yaml` (descriptions). No migration and no new dependency.

## API contract

No new endpoint. When someone gets or loses the right to read, the live event `chat_changed` goes to the other side, so the line about a wali changes at once.

## Data and transaction behaviour

Nothing new is stored. The table `wali_access` of the technical design is not needed, because the role is in `representative_links` (M2-20).

## Authorization behaviour

A wali has `read_conversations` and never `send_messages`, so the rules of M6-04 already cover most of this slice. It adds the live event and the tests for a wali.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2 | `403` | "You do not have permission to do this." |
| AC-5 | `403` | The shared answer `NotVerified` |

## Observability behaviour

Never log who reads which chat.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP and WebSockets, every chat endpoint with a wali's login | `internal/chat` |
| Real use | Owner, with a wali's login, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-3, AC-7, AC-8 | Passed at once, because of M6-01 to M6-08 | pass |
| AC-4, AC-6 | No live event reached the other side | pass |
| AC-5 | Passed at once, after a wrong status in the test was corrected | pass |

- The event also goes to ended chats, because they can still be read and show `chatReaders` too.
- It comes only when the kind of reader changes: confirmed, removed, or changed to or from a role or permission that reads. Verifying the ID sends none, because `chatReaders` doesn't depend on it (M5-04).
- The wali's own app gets no event when the role is taken away. Its next request fails.

Decided by the owner on 2027-01-01: A wali can read all earlier messages. The other side sees it in the chat, but gets no notification.
