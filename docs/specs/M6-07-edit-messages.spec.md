# M6-07: Edit messages

Status: implemented

## Goal

The sender can correct a message for a short time, and the original text is kept (DEC-074, DEC-062).

## Non-goals

- Deleting a message. Editing an image. Showing users the older texts.
- Showing the original to a moderator: M7-02.

## Acceptance criteria

- **AC-1 (AC-CHT-002):** Given Ali edits a message in time, then Hafsa sees the new text with "Edited", at once if she is online.
- **AC-2 (AC-CHT-003):** Given she has not opened it, then he can edit it for 3 hours after sending.
- **AC-3 (AC-CHT-009):** Given she opened it, then he can edit it only in the next 15 minutes, and never later than 3 hours after sending.
- **AC-4:** Given read receipts are off for one of them, then he can edit it only for 15 minutes after sending. So the time never shows whether she opened it.
- **AC-5:** Given Farhan wrote it, then only Farhan can edit it, not Ali, and the other way round.
- **AC-6:** Given the chat ended, or Farhan may no longer write, then editing is refused.
- **AC-7:** Given the new text has a link, is empty or is too long, then it is refused and the old one stays.
- **AC-8:** Given he edits it three times, then all earlier texts are kept with their times.
- **AC-9:** Given he saves the same text, then nothing changes and there is no "Edited".

## Affected modules

`internal/chat`, one migration, `openapi.yaml`. No new dependency.

## API contract

`PATCH /api/v1/chats/{id}/messages/{messageId}`, with `{ "text" }`. Success: `200` the message.

- A message gets `edited` and `editableUntil`, a time or `null`. It is set only for the user's own messages.
- New live event `message_changed`, with the whole message.

## Data and transaction behaviour

- New table `message_versions`: the message, its earlier text and until when it was shown. It is saved together with the new text.
- The time of opening comes from M6-02. An edit doesn't make a message unread again, and sends no notification.
- An edit counts as a message for the limits of M6-05.

## Authorization behaviour

Only the account that sent it, with the same checks as for sending.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Too late | `409` | "This message can no longer be edited." |
| AC-5, or not in this chat | `404` | "Message not found." |
| AC-6, AC-7 | As for sending | As for sending |

## Observability behaviour

Log the cause of a `500`. Never log a text.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP and WebSockets with a fake clock, just before and just after each limit | `internal/chat` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-8, AC-9 | Did not compile, because there was no way to edit | pass |
| AC-2 to AC-4 | A message could be edited at any time | pass |
| AC-5 | Everyone who could write in the chat could edit it | pass |
| AC-6, AC-7 | Passed at once, because editing uses the checks of sending | pass |
| The limits of M6-05 | Edits were not counted | pass |

- `editableUntil` is also `null` when the time is over, the chat has ended, or the sender may not write now.
- Saving the same text gives `200` also when the time is over or the chat has ended, because nothing changes. So the app can safely try again when it got no answer.
- When the app sends the first text of an edited message again, it gets the message as it is now.
- When the other person opens a message, the sender gets the `receipts` event with "read", but no new `editableUntil`. The app must load the messages again, or count 15 minutes itself.
- A representative who later changes to the other side can't edit what they wrote before.

Decided by the owner on 2027-01-01: Never later than 3 hours after sending. If read receipts are off for one of them, 15 minutes after sending.
