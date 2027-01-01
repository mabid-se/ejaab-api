# M6-11: Full push notifications

Status: implemented

## Goal

People hear about new messages when the app is closed, and can switch some kinds of notifications off.

## Non-goals

- Names or message text in a notification (DEC-152). Web notifications: M12.
- A list of old notifications, quiet hours, or silencing one chat.

## Acceptance criteria

- **AC-1:** Given Hafsa's app is closed, when Ali writes, then she gets "You have a new message."
- **AC-2:** Given her app is open on any phone, then she gets no notification, because the message arrives live.
- **AC-3:** Given Ali writes ten messages in a row, then she gets one notification for this chat. The next comes only after she opened the chat, or after 24 hours.
- **AC-4:** Given Farhan may write for her, then he gets one too. A wali and someone who may only read get none.
- **AC-5:** Given she has no phone registered, then she gets an email with the same general text (M2-23), under the rule of AC-3.
- **AC-6:** Given she switches messages, invitations or reminders off, then she gets none of that kind, also not by email.
- **AC-7:** Given any switch, then news about verification, her profile, her ID document and her representatives always arrives.
- **AC-8:** Given she has never chosen, then everything is on. Farhan's switches are his own.

## Affected modules

`internal/notify`, `internal/chat`, `internal/accounts`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/account/notifications` | none | `200` `{ "messages", "invitations", "reminders" }` |
| `PUT /api/v1/account/notifications` | the same three, `true` or `false` | `204` |

New notification `message_received`. Every kind belongs to one switch or to none:

| Switch | Notifications |
| --- | --- |
| `messages` | `message_received` |
| `invitations` | `invitation_received`, `invitation_accepted` |
| `reminders` | `invitation_reminder`, `consent_reminder` |
| always on | `profile_changed`, `representative_waiting`, `access_changed`, `review_updated`, `document_expiry` |

## Data and transaction behaviour

- `accounts` gets three columns, all on at first. `chat_members` gets the time of the last notification, which is emptied when the chat is opened.
- The switch is checked in `notify`, in one place, so no later notification can forget it.

## Authorization behaviour

Any logged-in user, for their own account.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| One of the three is missing | `400` | That field: "Please choose on or off." |

## Observability behaviour

As in M2-23.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5 | WebSockets, a fake Expo and a fake email service | `internal/chat` |
| AC-6 to AC-8 | A table of every kind of notification | `internal/notify`, `internal/accounts` |
| Real phone | Owner, with `ejaab-mobile` closed | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Nobody was notified | pass |
| AC-2 | Passed at once, because AC-1 already sent only to people without a connected phone | pass |
| AC-3, AC-5 | Every message sent a notification | pass |
| AC-4 | A wali and someone who may only read were notified too | pass |
| AC-6, AC-7 | No switch turned anything off | pass |
| AC-8 | The endpoint did not exist | pass |

- "Opened the chat" is `POST /api/v1/chats/{id}/read`. Loading the list of chats doesn't count.
- A candidate whose own verification ended can still read the chat, so they are still notified.
- Messages that come while the switch is off don't hold back the first notification after it is on again.
- A phone that loses its network without closing the app counts as open for up to a minute. A message in that minute gives no notification.

Decided by the owner on 2027-01-01: One notification per chat until it is opened or 24 hours pass, and none for a wali. Messages, invitations and reminders can be switched off, the rest can't.
