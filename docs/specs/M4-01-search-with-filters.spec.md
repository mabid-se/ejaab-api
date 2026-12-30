# M4-01: Search with filters

Status: implemented

## Goal

A verified user searches for candidates of the opposite gender with their own filters and gets a page of cards (DEC-053, DEC-067).

## Non-goals

- Hiding people because of blocks, rejections and so on: M4-02. Cards for unverified users: M4-03.
- Opening a profile: M4-04. Saving a search. Sorting by how well someone fits.

## Acceptance criteria

- **AC-1 (DEC-067):** Given Ali searches without filters, then he sees only women who are discoverable (M3-05), the newest profile first. There is no gender filter.
- **AC-2:** Given he filters on age 25 to 30 and two cities, then he sees only women who match both filters. One of the two cities is enough.
- **AC-3:** Given he chooses a first-level option, such as "Engineering", then everything under it counts too.
- **AC-4 (FR-MAT-021):** Given Hafsa has "must live in Pakistan" as Mandatory and Ali lives in the UK, then he still finds her.
- **AC-5:** Given Hafsa's smoking answer is "Only me" or empty, when Ali filters on smoking, then she is not in the results. Without that filter she is.
- **AC-6 (AC-PRV-003):** Given a card, then it has only what Ali may see: Hafsa's surname, city or profession is left out if she hides it, and so is a photo he may not see. If her photos are blurred, there is no photo yet (M4-03).
- **AC-7:** Given a filter that doesn't exist, such as `caste`, or a wrong value, then it is refused.
- **AC-8:** Given 45 results, then page 3 has 5 cards, and nobody is on two pages.
- **AC-9:** Given Farhan represents Ali and may browse, then he gets Ali's results. A Wali is refused.

## Affected modules

New folder `internal/matching`, `internal/profiles` (shares its checks and visibility rules), `openapi.yaml`. No migration and no new dependency.

## API contract

`POST /api/v1/search` with `{ "filters": [{ "field", "values", "min", "max" }], "page": 1 }` gives `200` `{ "data": [card], "meta" }`, 20 to a page. It is a `POST` so that filters about religion are never in a web address, which servers often log.

- A filter looks like a preference (M2-09), without a level. All filters must match.
- Fields: `age`, `heightCm`, `maritalStatus`, `sect`, `practice`, `prayer`, `hijab`, `beard`, `halalDiet`, `revert`, `smoking`, `nationality`, `country`, `city`, `educationLevel`, `fieldOfStudy`, `profession`, `language`.
- `movement` and `madhhab` are not offered: they are hidden by default, so almost nobody would be found.
- A card is `{ "id", "firstName", "lastName", "age", "country", "city", "profession", "photo" }`. `photo` is `{ "url", "blurred" }` or `null`: the first photo that Ali may see. Hidden and empty answers are both `null`.

## Data and transaction behaviour

Read only. Reads `discoverable_candidates`, so that rule stays in one place. Nobody is connected until M5, so only the level `verified_users` counts as visible.

## Authorization behaviour

Uses the check of M3-12. The searcher is the candidate of the login. A representative also needs the permission `browse` (M2-20).

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Not verified | `403` | As in M3-12, until M4-03 |
| AC-9, a Wali | `403` | "You do not have permission to do this." |
| AC-7, or the same field twice | `400` | Field `filters[0].field` or `filters[0].values`: "Please choose from the options." |
| Wrong range | `400` | Field `filters[0].min`: "Please enter a valid range." |
| `page` below 1 | `400` | Field `page`: "Please enter a valid page." |
| Photo storage does not answer | `503` | As in M2-13 |

## Observability behaviour

Log the cause of a `500`. Never log filters or results. The app reports the search as a usage event (M1-19).

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database | `internal/matching` |
| Every filter field | HTTP, a table with one match and one miss | `internal/matching` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-30):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-8, AC-9 | `404`: the endpoint did not exist | pass |
| AC-2, AC-3, AC-5, AC-7, every filter field | Filters were ignored | pass |
| AC-4 | Passed at once: search never reads the preferences of others | pass |
| AC-6 | Hidden answers and photos were on the card | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |

Decided while building:

- "Newest" is when the profile was made, not when it was approved.
- A filter with an option that an admin has hidden is refused.
- Only a man can filter on hijab and only a woman on beard, as with preferences.
- `blurred` (M4-03) and `shortlisted` (M4-14) are in `openapi.yaml` already, but the answer gets them only in those slices.

Decided by the owner on 2026-12-30: Someone who hides or did not answer a filtered question is not in the results.
