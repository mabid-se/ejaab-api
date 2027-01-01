# M6-05: Text checks and limits

Status: implemented

## Goal

Messages with links are stopped automatically, and nobody can flood others (DEC-060, DEC-112, NFR-036).

## Non-goals

- A list of bad words in three languages. Abuse is reported to a person (M7).
- Checking with an AI model, or sending any text to another company.
- A limit on phone numbers in the free tier: M14 (DEC-117).

## Acceptance criteria

- **AC-1 (DEC-112):** Given Ali's message has a web address, such as "bit.ly/abc" or "www.example.com", then it is not sent, and he is told why.
- **AC-2:** Given it has a phone number, an email address or a user name, then it is sent. They are connected, so they may exchange these (DEC-095).
- **AC-3:** Given it has normal text such as "3.5 years" or "ok.thanks", also in Urdu, then it is sent.
- **AC-4:** Given Ali sent 30 messages in the last minute, in all chats together, then the next one is refused until a minute has passed.
- **AC-5:** Given he sent 1,000 messages in the last 24 hours, then the next one is refused.
- **AC-6:** Given Farhan writes for Ali, then each of them has their own limit.
- **AC-7:** Given the app repeats a message that was saved already, then it doesn't count again.

## Affected modules

`internal/chat`, `internal/profiles` (the link check is split from the contact check), `openapi.yaml`. No migration and no new dependency.

## API contract

No new endpoint. `POST /api/v1/chats/{id}/messages` gets the errors below.

## Data and transaction behaviour

Nothing extra is stored: the API counts the saved messages of this account. The two numbers are constants in the code.

## Authorization behaviour

As in M6-04.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-1 | `400` | Field `text`: "Please remove the link. Links are not allowed in chats." |
| AC-4 | `429` | "You are sending messages too fast. Please wait a moment." |
| AC-5 | `429` | "You have sent too many messages today. Please try again later." |

## Observability behaviour

Log the cause of a `500`. Never log the refused text.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-3 | A table of texts in English, Urdu and Roman Urdu | `internal/profiles` |
| AC-4 to AC-7 | HTTP with the local database and a fake clock | `internal/chat` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | No link was found, and the message was sent | pass |
| AC-2, AC-3 | Passed at once, because nothing was refused yet | pass |
| AC-4 to AC-7 | The message over the limit was sent | pass |

- A link is `http:`, `www.`, or a name with a common ending such as ".com" or ".pk". Endings that are also words, such as ".me" and ".ly", need a "/" after them. Rare endings without `http` or `www`, such as "example.xyz", are not found, or normal text would be refused.
- Profile texts use the same link check. Only one thing changed for them: "awww.so nice" is no longer refused.
- Messages of one account wait for each other, so several at the same moment can't pass the limit together.

Decided by the owner on 2027-01-01: Phone numbers and emails are allowed, links are not. 30 messages a minute and 1,000 a day for each person.
