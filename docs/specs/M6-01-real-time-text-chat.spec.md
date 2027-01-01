# M6-01: Real-time text chat

Status: implemented

## Goal

Two connected candidates send each other text messages that arrive at once (DEC-064, DEC-077, DEC-151).

## Non-goals

- Representatives: M6-04. A wali: M6-09. Receipts: M6-02. Online and typing: M6-03. Links and limits: M6-05. Push: M6-11.
- Deleting a message: no such option exists (AC-CHT-001). Voice notes and video calls.
- End-to-end encryption (DEC-060). Searching in messages.

## Acceptance criteria

- **AC-1 (AC-INV-001):** Given Hafsa accepted Ali's invitation, then both see a chat with each other, also before the first message.
- **AC-2 (NFR-002):** Given both have the app open, when Ali sends "Salam", then Hafsa gets it within 2 seconds, on each of her phones.
- **AC-3 (NFR-013):** Given Hafsa was offline, then she finds all messages, in the right order, when she opens the chat.
- **AC-4:** Given the app sends the same message twice because the network failed, then it is saved once.
- **AC-5:** Given a message is empty, or longer than 2,000 characters, then it is refused.
- **AC-6 (AC-INV-006):** Given Hafsa ended the connection or blocked Ali, then neither can send, and both can still read the old messages. Nothing says who ended it.
- **AC-7:** Given they connect again later, then the same chat opens again, with all earlier messages. Two people never have a second chat.
- **AC-8:** Given Ali is not verified, for example because his ID expired, then he can read but not send.
- **AC-9:** Given Bilal uses the ID of their chat, then he gets `404`, and he never receives a live event of it.
- **AC-10:** Given Ali's login expires or the line drops, then the live connection closes, and no message is lost.

## Affected modules

New folder `internal/chat`. `internal/invitations` (accepting makes or reopens the chat). `internal/httpx` (the request log must let a live connection through), `internal/auth`, `main.go`, one migration, `openapi.yaml`.

New dependency, already approved in DEC-151: **`gorilla/websocket`**. Go's standard library has no WebSockets.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/chats?page=1` | none | `200` `{ "data": [chat], "meta" }`, the newest activity first, 20 to a page |
| `GET /api/v1/chats/{id}` | none | `200` a chat |
| `GET /api/v1/chats/{id}/messages?before=<message ID>` | none | `200` `{ "data": [message] }`, the newest first, up to 50 |
| `POST /api/v1/chats/{id}/messages` | `{ "id", "text" }` | `201` the message, or `200` if it was saved before |
| `GET /api/v1/live` | WebSocket, with the access token in the `Authorization` header | Live events |

- A chat is `{ "id", "status", "name", "candidate", "lastMessage", "unread" }`. Two people keep the same chat ID forever. A connection (M5-04) gets `chatId`, so the app can open the chat from there.
- `status` is `open` or `ended`. `candidate` is the card, or `null` when the profile can't be opened. `name` is always the first name.
- A message is `{ "id", "mine", "text", "sentAt" }`. `mine` is true for everything from the user's own side. The app makes the random `id`, which is how AC-4 works.
- `POST /api/v1/chats/{id}/read` comes with M6-02. Until then `unread` counts all messages from the other side.
- A live event is `{ "type", "chatId", … }`. This slice has `message` and `chat_changed`, which means "load this chat again".
- After each new live connection, the app loads the chats and the open chat again.

## Data and transaction behaviour

- New table `chats`: one row for each pair of candidates, made when they first connect. The migration adds the chats of connections that exist already. Whether a chat is open comes from `connections`.
- New table `messages`: the app's ID, chat, sender account and side, text, time, and a number that gives the order.
- A message is saved first and then sent live. Saving locks the chat, and so does ending, blocking or accepting. So a message and the end of the connection never cross.
- Who is connected is kept in the memory of the one server. Who may receive an event is read from the database each time.
- The live connection closes when the access token expires (15 minutes). The app refreshes it and connects again. A phone that stops answering is closed after 60 seconds.
- Messages are encrypted on the way by HTTPS and at rest by Neon (FR-CHT-010).

## Authorization behaviour

Only the two candidates. Reading works without verification, because it is their own history. Sending needs it.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-5 | `400` | Field `text`: "Please write a message of up to 2,000 characters." |
| The ID belongs to another message, or is not an ID | `400` | Field `id`: "Please send the message again." |
| AC-6 | `409` | "This chat has ended." |
| AC-8 | `403` | The shared answer `NotVerified` |
| AC-9 | `404` | "Chat not found." |

## Observability behaviour

Log the cause of a `500` and the number of live connections. Never log a message, or who talks to whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP and real WebSockets with the local database | `internal/chat` |
| AC-6, AC-7 | Ending and connecting again; a message and the end of the connection at the same moment | `internal/chat` |
| Real use | Owner, with two phones, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-3 to AC-9 | `501`, the endpoints did nothing yet | pass |
| AC-2, AC-10 and the live events | the live connection was refused | pass |

Decided by the owner on 2027-01-01: Messages have up to 2,000 characters. Both can still read the chat after the connection ended or one blocked the other, and nobody is told who did it. When two people connect again, they continue in the same chat.
