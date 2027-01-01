# M6-10: Chat profile states

Status: implemented

## Goal

A chat behaves correctly when one of the two is hidden, unavailable or deleted (DEC-061).

## Non-goals

- Deactivating and deleting an account: M7-07 and M7-08. They only have to set the state, and the chat then follows.

## Acceptance criteria

- **AC-1 (AC-CHT-004):** Given Hafsa hides her profile from everyone, then her chat with Ali continues normally.
- **AC-2:** Given she marked "Found my match", then her existing chats continue too.
- **AC-3:** Given her ID document expired, or her profile is not approved any more, then Ali sees "This member is temporarily unavailable" and can't write. He can still read.
- **AC-4:** Given she is verified again, then the chat continues by itself.
- **AC-5:** Given her account or profile is deleted, then the chat is closed for good, her name is "Deleted member", and there is no photo or card. Ali can still read.
- **AC-6:** Given the chat is paused or closed, then her online status and last-seen time are hidden.
- **AC-7:** Given the connection ended and she is unavailable too, then Ali sees only that the chat has ended.
- **AC-8:** Given her state changes while Ali has the chat open, then he sees it at the latest when he sends or loads the chat again.

## Affected modules

`internal/chat`, `openapi.yaml`. No migration and no new dependency.

## API contract

The `status` of a chat gets two more values:

| `status` | When | Writing |
| --- | --- | --- |
| `open` | Both are live, also when hidden or matched | yes |
| `paused` | The other person is not live now | no |
| `ended` | The connection ended, or one blocked the other | no |
| `deleted` | The other person is deleted. This wins over all others | no |

The app writes the sentence for each status. `name` is "Deleted member" for `deleted`.

## Data and transaction behaviour

Nothing new is stored. The status is worked out with the view `live_candidates` (M5-09), so M7-07 adds deactivation in one place. AC-CHT-005 is finished there.

## Authorization behaviour

As in M6-04.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Writing in a `paused` chat | `409` | "This member is temporarily unavailable." |
| Writing in a `deleted` chat | `409` | "This chat has ended." |

## Observability behaviour

Log the cause of a `500`. Never log the state of a person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database, a table of every state | `internal/chat` |
| Real use | Owner, by hiding a profile, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-4, AC-7 | Passed at once, because of M5-09 and M6-01 | pass |
| AC-3, AC-5, AC-8 | The chat stayed `open`, and the message was sent | pass |
| AC-6 | Online and typing were still shown | pass |

- A `deleted` chat has an empty `chatReaders`, because the representatives of a deleted person can't read it either.
- The status is only about the other person. Whoever is not verified sees their own chats as before, and sending gives `403` (M6-01).
- For M7-07: someone who is verified but not live can still write in their own chats. Nobody is in that state today. Deactivation must refuse it.
- A test of M6-04 wrote to a person whose ID had expired. That is refused now (AC-3), so the test was changed.

Decided by the owner on 2027-01-01: While someone's ID is expired, the chat is paused, and the other person sees "temporarily unavailable".
