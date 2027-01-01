# M6-08: Archive conversation

Status: implemented

## Goal

A user puts a chat away in their own inbox. Nobody else notices (DEC-075).

## Non-goals

- Deleting a chat. Silencing a chat that stays archived.

## Acceptance criteria

- **AC-1 (AC-CHT-010):** Given Ali archives his chat with Hafsa, then it leaves his inbox and is under "Archived". Hers is unchanged, and she is not told.
- **AC-2:** Given he takes it out again, then it is back in its place by time.
- **AC-3:** Given a new message arrives, from either side, then the chat comes back to his inbox by itself.
- **AC-4:** Given Farhan archives Ali's chat, then it stays in Ali's inbox, and the other way round.
- **AC-5:** Given a chat has ended, then it can be archived too.
- **AC-6:** Given he archives it twice, then nothing else happens.

## Affected modules

`internal/chat`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `PUT` and `DELETE /api/v1/chats/{id}/archive` | `204`, also if nothing changes |
| `GET /api/v1/chats?archived=true` | `200`, as the normal list. Without it, archived chats are left out |

A chat gets `archived`.

## Data and transaction behaviour

`chat_members` gets the time of archiving. A new message empties it for everyone in the chat, in the same transaction. An edit doesn't.

## Authorization behaviour

Everyone who may read the chat (M6-04), also a wali, for their own inbox only.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Someone else's chat | `404` | "Chat not found." |

## Observability behaviour

Log the cause of a `500`.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6 | HTTP with the local database | `internal/chat` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Did not compile, because there was no way to archive | pass |
| AC-2 | The chat stayed in the archive | pass |
| AC-3 | The chat stayed in the archive after a new message | pass |
| AC-4 | The archives were separate at once, but a new message did not bring the chat back | pass |
| AC-5, AC-6 | Passed at once, because of AC-1 | pass |

- Connecting again without a message leaves an archived chat in the archive.
- Another phone of the same account sees the change when it loads the chats again. There is no live event for it.
- `archived` with another value than `true` or `false` gives `400`.

Decided by the owner on 2027-01-01: A new message brings an archived chat back to the inbox.
