# M6-03: Typing and online status

Status: implemented

## Goal

Connected people see when the other is online, was last seen or is typing, unless the other switched it off (DEC-063, DEC-064).

## Non-goals

- Online status outside the chat, such as on cards or in search.
- Showing whether a representative is online.

## Acceptance criteria

- **AC-1:** Given Hafsa has the app open, then Ali sees "online" in their chat. When she closes it, he sees when she was last there.
- **AC-2 (AC-CHT-007):** Given Bilal is not connected with her, or their connection ended, then he never sees either.
- **AC-3 (AC-CHT-006):** Given she switched it off, then Ali sees neither online, last seen nor typing. She still sees his.
- **AC-4:** Given she types, then Ali sees it within 2 seconds, and it stops about 5 seconds after she stops.
- **AC-5 (FR-CHT-043):** Given Farhan types for Ali, then Hafsa sees "Farhan" with his relationship.
- **AC-6:** Given Farhan is online and Ali is not, then Hafsa doesn't see "online".
- **AC-7:** Given she has two phones open and closes one, then she is still online.
- **AC-8:** Given someone may not write in the chat, then their typing is ignored.

## Affected modules

`internal/chat`, `internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

- A chat gets `presence`: `{ "online", "lastSeenAt" }`, or `null` when it may not be shown. Nothing says why.
- `PUT /api/v1/profile/privacy/chat` also gets `onlineStatus`. Both switches are sent together.
- New live events `presence` and `typing`. `typing` has `sentBy`, as on a message.
- The app sends `{ "type": "typing", "chatId" }` over the live connection, at most every 3 seconds while someone types. It is the only thing the app sends there.
- The app closes the live connection when it goes to the background.

## Data and transaction behaviour

- Online is known from the live connections in memory. The last-seen time is saved when the last one closes, and also when one opens, in case the server stops.
- Typing is never saved.

## Authorization behaviour

Everyone who may read the chat sees it, while the connection is open. The switch: only the candidate. Representatives have no switch, because only their typing is ever shown.

## Error behaviour

A wrong or unknown live message is ignored. More than 10 in one second closes the connection.

## Observability behaviour

Never log who is online or typing.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | WebSockets with the local database | `internal/chat` |
| Real use | Owner, with two phones, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-7 | `presence` was missing, no live event, no switch | pass |
| AC-8 | no typing event at all | pass |

- The tests use the real clock, because only the limit of 10 messages in one second depends on it.
- The app hides "typing" 5 seconds after the last event (AC-4). The API only passes each event on at once.
- Only the other side gets `presence` and `typing`. To their own side, typing without a name would look like the other person.
- The switch sends a `presence` event at once, with `null` when switched off. Otherwise Ali's app would go on showing "online". While it is off, coming and going sends nothing.
- A representative's typing is also shown when the candidate has switched it off, because the switch is only about the candidate.

Decided by the owner on 2027-01-01: One switch hides online, last seen and typing. Whoever switches it off still sees the others.
