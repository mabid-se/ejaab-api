# M2-02: Education and profession

Status: implemented

## Goal

A candidate chooses their education and profession from the admin's lists, and can add a job title (DEC-092).

## Non-goals

- Typing an education or profession that is not in the list. "Other" exists, and an admin can add options (M2-16).
- Income, employer, school name, or proof.

## Acceptance criteria

- **AC-1:** Given Hafsa chooses a level, a specialisation and a role, when she reads her profile, then she sees each with its name, and the name of its first level.
- **AC-2:** Given no second-level option fits, when Ali chooses only "Engineering" or only "IT", then it is accepted.
- **AC-3:** Given Hafsa writes a job title of up to 80 characters, then it is saved. It is only shown, never used for matching.
- **AC-4:** Given the job title has contact details (rule in M2-04), then it is refused.
- **AC-5:** Given an option is unknown, hidden or from another list, then it is refused. One she already had stays allowed after it is hidden.
- **AC-6:** Given Hafsa sends nothing for an answer, then it becomes empty. All of them are optional.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. The check for contact details starts here as a plain function; M2-04 uses the same one. No new dependency.

## API contract

`PUT /api/v1/profile/education-and-work`, with `{ "educationLevelId", "fieldOfStudyId", "professionId", "jobTitle" }`. Success: `204`.

In `GET /api/v1/profile`, `educationAndWork` has `educationLevel`, `fieldOfStudy`, `profession` and `jobTitle`. Each chosen option is `{ "id", "name", "parentName" }`, where `parentName` is `null` for a first-level option.

## Data and transaction behaviour

Four new columns on `candidates`. Three point to `options`, so a renamed option changes everywhere.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-5 | `400` | The field: "Please choose one of the options." |
| Job title too long | `400` | Field `jobTitle`: "Please use up to 80 characters." |
| AC-4 | `400` | Field `jobTitle`: "Please remove contact details, such as phone numbers, emails and links." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- The contact check already has all the rules of M2-04, because AC-4 needs them.
- Two years, such as `2012-2016`, are left out before the digits are counted, so "BSc 2012-2016. 2 years of work" is accepted.
- Web addresses that end in `.net` are only found with `www.`, `http` or a `/` after them, because "ASP.NET developer" is a normal job title. `.me`, `.io` and `.ly` need the `/` too.
- An option is also hidden when its first-level option is hidden, as with cities.
- A job title is one line: line breaks become spaces, and spaces around it are removed.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-3, AC-6 | Nothing was saved, and the section was not in the profile | pass |
| AC-4 | The job title was saved, and the check found nothing | pass |
| AC-5 | Wrong answers were saved or gave `500` | pass |
| Only a logged-in candidate | Passed at once, because the shared function already had it | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
