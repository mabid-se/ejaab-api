# M2-04: Free-text sections

Status: implemented

## Goal

A candidate writes "About me", "About my family" and "What I'm looking for". Text with contact details can't be saved (DEC-095).

## Non-goals

- Finding demands about caste or complexion (DEC-073): a moderator does this in M3-04, and automatic checks come in M3-07.
- Finding every trick, such as a number written in words. Moderators catch those too.

## Acceptance criteria

- **AC-1:** Given Hafsa writes up to 1,000 characters in each text, then they are saved, and she sees them with their line breaks.
- **AC-2:** Given a text has more than 1,000 characters, then it is refused. An Urdu letter counts as one character.
- **AC-3 (AC-PRF-012):** Given "About my family" has a phone number, when she saves, then nothing is saved, and that text is named.
- **AC-4:** Given a text has one of these, then it is refused: `0300 1234567`, `+92-300-123.4567`, `۰۳۰۰۱۲۳۴۵۶۷`, `ali@example.com`, `www.example.com`, `example.pk/ali`, `@ali_khan`.
- **AC-5:** Given a text has one of these, then it is accepted: "born in 1995", "2015-2019", "5 brothers, 2 sisters", "We are a Syed family from Multan", "MSc.Physics".
- **AC-6:** Given Hafsa sends an empty text, then it becomes empty. All three are optional.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. Uses the contact check from M2-02 (`internal/profiles/contact.go`), which already has all the rules below. No new dependency.

## API contract

`PUT /api/v1/profile/texts`, with `{ "aboutMe", "aboutMyFamily", "lookingFor" }`. Success: `204`. `GET /api/v1/profile` returns `texts` in the same shape.

## The contact check

A plain function without database access. It finds:

- 7 or more digits, in Latin, Arabic or Urdu numerals, also with spaces, dots, hyphens or brackets between them. Two years, such as `2015-2019`, are allowed.
- An email address.
- A web address: `http`, `www.`, or a name with a common ending such as `.com` or `.pk`.
- `@` followed by a name.

## Data and transaction behaviour

Three new columns on `candidates`. Spaces at the start and end are removed.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2 | `400` | The field: "Please use up to 1,000 characters." |
| AC-3, AC-4 | `400` | The field: "Please remove contact details, such as phone numbers, emails and links." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log a text, or that one was refused.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-3, AC-6 | HTTP with the local database | `internal/profiles` |
| AC-4, AC-5 | The check alone, with a table of examples | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- Spaces around a text don't count towards the 1,000 characters. A line break counts as one.
- Other control characters, such as tabs, become spaces, as in the job title.
- A text that is too long and has contact details gets the message about the length first.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-6 | The endpoint did not exist (`404`) | pass |
| AC-2 | A text that was too long gave `500` | pass |
| AC-3 | Texts with contact details were saved | pass |
| AC-4, AC-5 | Built and tested in M2-02 (`contact_test.go`) | pass |
| Only a logged-in candidate | The endpoint did not exist (`404`) | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
