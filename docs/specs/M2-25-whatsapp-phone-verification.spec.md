# M2-25: Verify a phone number with WhatsApp

Status: implemented

## Goal

A candidate proves for free that a phone number is theirs, by sending us a ready-made WhatsApp message (DEC-108).

## Non-goals

- Paid SMS codes. Sending any WhatsApp message ourselves, also no reply: the app shows the result.
- Showing the "Not verified" label to others: M5-12.

## Acceptance criteria

- **AC-1:** Given Hafsa has added her number, when she starts, then she gets a link that opens WhatsApp with a message to us, such as "Ejaab code: 7K4M9QXT".
- **AC-2:** Given she sends it from that number within 30 minutes, then her number is verified, and the app sees it when it asks again.
- **AC-3:** Given the message comes from another number, then nothing is verified.
- **AC-4:** Given the code is wrong, older than 30 minutes, already used or replaced by a newer one, then nothing is verified.
- **AC-5:** Given she changes or removes her number, then it is no longer verified, and old codes stop working. Changing only Private or Open keeps it verified.
- **AC-6:** Given a message to our endpoint is not signed by Meta, then it is refused.
- **AC-7:** Given Meta sends the same message twice, or one without a phone number, or another kind of message, then the API answers `200` and nothing breaks.
- **AC-8:** Given she has no number, then starting is refused. After 10 starts in 24 hours, the next one is refused.
- **AC-9:** Given the two secrets are not set, or the number is still the made-up one, then starting gives a "not available" error. Everything else works.

## Affected modules

- New folder `internal/whatsapp`: the endpoint that Meta calls. `internal/profiles`, `internal/config`, `.env.example`, one migration, `openapi.yaml`.
- New setup guide `docs/WHATSAPP_SETUP.md`, in short steps.
- New file `internal/config/constants.go`, the one place for values that are not secret and may change later (owner, 2026-12-27). It gets `WhatsAppNumber`, and the link address from M2-19 joins it.
- `WhatsAppNumber` starts as `15555550100`. This number is made up and belongs to nobody, so a code can never reach a stranger. The owner replaces it with the real one.
- New optional variables: `WHATSAPP_APP_SECRET` and `WHATSAPP_VERIFY_TOKEN`. They are secret, so they stay in `.env`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/profile/phone/verification` | none | `201` `{ "url", "expiresAt" }` |
| `GET /api/v1/webhooks/whatsapp` | Meta's setup check | `200`, repeats Meta's `hub.challenge` |
| `POST /api/v1/webhooks/whatsapp` | Meta's message | `200` |

The app opens `url`, then reads `phone.verified` from `GET /api/v1/profile/privacy` when the user comes back.

## Data and transaction behaviour

- New table `phone_codes`: candidate, number, scrambled code, created time, used time. One new column on `candidates`: when the number was verified.
- Message texts and senders are never saved.
- Checked in Meta's documentation on 2026-12-27: people can hide their number behind a WhatsApp username, but a business still gets the number of someone who messaged it in the last 30 days. Receiving messages is free.

## Authorization behaviour

Only the candidate can start. Meta's endpoint has no login: the signature of every message is checked with the app secret first.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-6 | `403` | "Not allowed." |
| AC-8, no number | `409` | "Please add your phone number first." |
| AC-8, too many | `429` | "Too many tries today. Please try again tomorrow." |
| AC-9 | `503` | "WhatsApp verification is not available right now." |

Everything else is as in M2-11.

## Observability behaviour

Log when a message arrives without a phone number, so we notice if Meta changes this. Never log a number, code or message.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database and messages signed with a test secret | `internal/whatsapp` |
| Real WhatsApp | Owner. Meta must reach the API over the internet, so on a server or through a tunnel | By hand |

Decided while building:

- The 30 minutes are measured when the message reaches the API, not when it was sent. If the API was down, the user gets a new link.
- A used, replaced or cancelled code is marked as used, not deleted, so it still counts for the 10 starts. A candidate's codes older than 24 hours are deleted at their next start.
- Two candidates can verify the same number, for example of a parent. The spec doesn't forbid it.
- Without both secrets, Meta's endpoint refuses everything. With them it also works while the number is still the made-up one, so the owner can set it up in any order.
- A signed body that the API can't read gives `200`, because Meta would send it again for 7 days.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-9 | The endpoints were empty: `200` with nothing in it | pass |
| Migration | Up, down and up again on a local database | pass |
| Real WhatsApp | Owner, with `docs/WHATSAPP_SETUP.md` | not yet run |
