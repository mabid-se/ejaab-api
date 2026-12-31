# M5-03: Invitation note

Status: implemented

## Goal

The sender can add a short introduction, without contact details (DEC-058).

## Non-goals

- A reply to a note, changing a sent note, or a voice note.
- A person who reads notes before they arrive. Reporting: M7.

## Acceptance criteria

- **AC-1:** Given Ali writes a note of up to 300 characters, then Hafsa reads it with the invitation, and he sees it in his sent list.
- **AC-2:** Given he leaves it out, or writes only spaces, then the invitation is sent without a note.
- **AC-3 (AC-INV-007):** Given the note has a phone number, email address or link, then nothing is sent until he removes it.
- **AC-4 (DEC-073):** Given it has a demand about caste or complexion, such as "only Rajput", also in Urdu, then nothing is sent. "We are a Syed family from Multan" is fine.
- **AC-5:** Given it is longer than 300 characters, then nothing is sent.
- **AC-6:** Given a note is refused, then the invitation doesn't count for the daily limit.
- **AC-7:** Given Farhan writes the note, then Hafsa sees that he sent it (M5-01).

## Affected modules

`internal/invitations`, `internal/profiles` (its text checks are shared), one migration, `openapi.yaml`. No new dependency.

## API contract

`POST /api/v1/invitations` gets an optional `note`. Every invitation gets `note`, a text or `null`.

## Data and transaction behaviour

One new, empty column on `invitations`. Spaces and line breaks are cleaned as in M2-04, and the word lists are those of M3-04.

## Authorization behaviour

As in M5-01. The note is only for the two sides.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `note`: "Please remove contact details, such as phone numbers, emails and links." |
| AC-4 | `400` | Field `note`: "Please remove demands about caste or complexion." |
| AC-5 | `400` | Field `note`: "Please use up to 300 characters." |

## Observability behaviour

Never log a note.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-7 | HTTP with the local database, also with Urdu text | `internal/invitations` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided by the owner on 2026-12-31: A note with a demand about caste or complexion is refused at once.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-7 | No `note` in the answer or the lists | pass |
| AC-2 | No `note` in the lists | pass |
| AC-3 to AC-6 | The invitation was sent | pass |

Decided while building:

- The note is checked before the other person is looked up. So a wrong note always gives the message about the note.
- As agreed in M3-04, a caste word is only a demand in the same sentence as a word such as "only", and a complexion word always counts. So "We are a Syed family and I am the only son" is refused too. In two sentences it is fine.
- The sender still sees their own note when the invitation is `unavailable`.
