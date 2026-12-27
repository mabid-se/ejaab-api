# M2-01: Basic profile fields

Status: approved

## Goal

A candidate saves their name, nationalities, origin, country and city, and can read their whole profile back (DEC-004, DEC-091). This slice also sets the rules that every later profile section follows.

## Non-goals

- What other people see: M4-04. Representatives: M2-17. Who may see each field: M2-15.
- Checking the name against an ID, and re-verification after a change: M3.
- Home address: never collected (DEC-014). Origin is only shown, not used for matching.

## Rules for every profile section (M2-01 to M2-08)

- `GET /api/v1/profile` returns the whole profile. Each section has its own `PUT`, which answers `204`.
- A `PUT` replaces its whole section. An answer that is left out or `null` becomes empty.
- If one answer is wrong, nothing is saved, and the first wrong field is named with a `400`.
- A fixed answer that is not in the list gets "Please choose one of the options."
- All sections save through one shared function, which locks the candidate row first. M2-17 and M2-21 then only have to change that one place.

## Acceptance criteria

- **AC-1:** Given Hafsa saves first name, surname, two nationalities, origin, country and city, when she reads her profile, then she sees them all, with her gender and her age. Her date of birth is not in it.
- **AC-2:** Given Ali has only one name, when he leaves the surname empty, then it is accepted.
- **AC-3:** Given a missing first name, a name over 50 characters, or a name with a digit, `@` or `/`, then it is refused.
- **AC-4:** Given no nationality, more than 5, the same one twice, or a code that is not a real country, then it is refused.
- **AC-5:** Given a country that is not open, then it is refused. Given Hafsa's saved country is closed later, then she can still save her other basics.
- **AC-6:** Given a city that is hidden or belongs to another country, then it is refused. A city she already had stays allowed after it is hidden.
- **AC-7:** Given Hafsa has not saved her basics, when she reads her profile, then the country is the one she gave at sign-up, and the other basics are empty.
- **AC-8:** Given answers that are needed to go live are missing, when she reads her profile, then `missing` lists them.
- **AC-9:** Given Hafsa has no gender and date of birth yet, or the user is a representative, when they open or save a profile, then it is refused.
- **AC-10:** Given Ali and Hafsa both have profiles, then each reads and changes only their own.

## Affected modules

- New folder `internal/profiles`. One migration, `internal/db`, `main.go`, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile` | none | `200` `{ "basics": {…}, "missing": ["city", "photo"] }` |
| `PUT /api/v1/profile/basics` | `{ "firstName", "lastName", "nationalities": ["PK"], "origin", "country", "cityId" }` | `204` |

- When read, `basics` also has `gender` and `age`, and `city` is `{ "id", "name" }`. Each later section adds its own object, always present, with `null` for empty answers.
- Countries are two-letter codes from a fixed list in the code. The apps show their names.
- The first nationality is the primary one.
- `missing` can hold `firstName`, `nationalities`, `country` and `city`. Later slices add `maritalStatus`, `sect` and `photo`.

## Data and transaction behaviour

- New columns on `candidates`, one per answer. One table is the simplest, because each person has each answer once.
- From now on the candidate's country is on `candidates`, because a representative's draft has no account (M2-17). `accounts.country` stays the answer from sign-up.

## Authorization behaviour

The logged-in candidate, for their own profile only. No ID is accepted.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `firstName` or `lastName`: "Please enter a name of up to 50 letters." |
| AC-4 | `400` | Field `nationalities`: "Please choose 1 to 5 countries." |
| AC-5 | `400` | Field `country`: "Ejaab is not available in your country yet." |
| AC-6 | `400` | Field `cityId`: "Please choose a city from the list." |
| AC-9 | `409` | "There is no profile yet." |
| Not logged in, database down | `401`, `500` | As in every endpoint |

## Observability behaviour

Log the cause of a `500`. Never log an answer.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP with the local database | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |
