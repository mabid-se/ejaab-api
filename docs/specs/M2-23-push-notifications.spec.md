# M2-23: Basic push notifications

Status: implemented

## Goal

The API can send a short, general notification to a user's phones through Expo (DEC-152). If the user has no phone registered, it sends an email instead.

## Non-goals

- The notifications themselves: M2-21 and M2-22 send the first ones.
- Names, details or message content in a notification. The app shows the details after login.
- Turning kinds of notifications on or off, a list of old notifications, and web notifications (M12).
- Asking Expo later whether a phone really received it.

## Acceptance criteria

- **AC-1:** Given Hafsa is logged in on a phone, when the app registers it, then a notification for her reaches that phone.
- **AC-2:** Given she has two phones, then both get it. Registering the same phone again changes nothing.
- **AC-3:** Given she logs out, or her login on that phone ends, then that phone gets no more.
- **AC-4:** Given Ali logs in on a phone that Hafsa used, when the app registers it, then it belongs only to Ali.
- **AC-5:** Given Expo says that a phone is no longer registered, then we forget it.
- **AC-6:** Given Hafsa has no registered phone, then she gets an email with the same general text.
- **AC-7:** Given Expo or the email service doesn't answer, then the action that caused the notification still succeeds.
- **AC-8:** Given any notification, then its text comes from a fixed list and has no name.

## Affected modules

`internal/notify` (sending), `internal/accounts` (registering), one migration, `main.go`, `openapi.yaml`. No new dependency: Expo is one ordinary web request, and needs no key.

## API contract

`PUT /api/v1/push-token`, with `{ "pushToken", "refreshToken" }`. Success: `204`.

- `pushToken` is Expo's address of the phone: `ExponentPushToken[…]`. The app sends it after each login and when it changes.
- `refreshToken` tells which login the phone belongs to. That is how AC-3 works without anything extra at logout.
- Each notification also has a `type`, such as `profile_changed`, so the app opens the right screen.

## Data and transaction behaviour

- New table `push_tokens`: token, session, created time. When the session is deleted, the database deletes the row too. Expired sessions are skipped.
- Sending starts after the transaction is saved, in the background, and is tried once.

## Authorization behaviour

Any logged-in user, for their own phone. The refresh token must belong to the same account.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Badly written `pushToken` | `400` | Field `pushToken`: "This phone could not be registered." |
| Wrong refresh token, or not logged in | `401` | "Please log in again." |
| Database down | `500` | "Something went wrong. Please try again." |

## Observability behaviour

Log Expo's short error code and the type of notification. Never log a push token, email or account.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | Local database, fake Expo and fake email service | `internal/notify`, `internal/accounts` |
| Real phone | Owner, from `ejaab-mobile`, on a real phone | By hand |

Decided while building:

- A login has one phone. If the app sends a new `pushToken` for the same login, it replaces the old one.
- If Expo no longer knows any of the user's phones, the user has no phone, so the email is sent.
- If Expo is down or refuses the request, there is no email: it is only logged.
- The fixed list has the four texts of M2-21 and M2-22. The email has the subject "You have a message on Ejaab".
- `main.go` only connects the endpoint. M2-21 connects the sending, with its first notification.
- Notifications are sent without a sound, because the spec doesn't ask for one.
- At most 100 phones of one user are notified, because Expo accepts 100 in one request.

Results (2026-12-28):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-4 | The endpoint was empty: `200`, and nobody was notified | pass |
| AC-5 to AC-8 | Sending was empty: no notification, email or log line | pass |
| Error table | `200` instead of `400`, `401` and `500` | pass |
| Migration | Up, down and up again on a local database | pass |
| Real phone | Owner, from `ejaab-mobile`, after M2-21 | not yet run |
