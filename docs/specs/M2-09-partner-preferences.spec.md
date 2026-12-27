# M2-09: Partner preferences

Status: implemented

## Goal

A candidate says what they look for in a partner, and whether each point is Mandatory or only Preferred (DEC-006, FR-MAT-001 to 003).

## Non-goals

- Using preferences to find people: M4. The limit on Mandatory: M2-12. The rough effect of Mandatory: M4-08.
- Showing preferences to others: they are private.

## Acceptance criteria

- **AC-1:** Given Hafsa wants an age of 25 to 30 as Mandatory and "never smokes" as Preferred, when she reads her preferences, then she sees both.
- **AC-2:** Given she saves the same field again, then the new one replaces the old one. Given she removes it, then it is "No Preference".
- **AC-3 (AC-PRF-002):** Given the field is marriage timeline, family role, movement or madhhab, when she sends Mandatory, then it is refused.
- **AC-4:** Given she accepts several values, such as Sunni and Just Muslim, then all are saved.
- **AC-5 (DEC-070):** Given she sends "Prefer not to say" as an accepted value, then it is refused.
- **AC-6:** Given a comparing field, such as living arrangement, when she has not answered that question herself, then it is refused. If she later empties her own answer, the preference is removed.
- **AC-7:** Given a range below 18, above 100, or with the minimum above the maximum, then it is refused. One side may be empty, but not both.
- **AC-8:** Given Ali wants a wife with a hijab, then it is accepted. A beard preference from him is refused, and the opposite for Hafsa.
- **AC-9:** Given unknown fields such as `caste` or `complexion`, then the result is `404`.

## Affected modules

`internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/preferences` | none | `200` `{ "data": [preference], "meta" }` |
| `PUT /api/v1/profile/preferences/{field}` | `{ "level", "values", "min", "max" }` | `204` |
| `DELETE /api/v1/profile/preferences/{field}` | none | `204`, also if there was none |

`level` is `mandatory` or `preferred`. A preference is the same with its `field`.

| Kind | Fields | Send |
| --- | --- | --- |
| Accepted values | `maritalStatus`, `sect`, `movement`, `madhhab`, `practice`, `prayer`, `hijab`, `beard`, `halalDiet`, `revert`, `smoking` | `values`: from M2-05, M2-06 and M2-08, as text (`"true"`) |
| Accepted values, from lists | `nationality`, `country`, `city`, `educationLevel`, `fieldOfStudy`, `profession`, `language` | `values`: country codes or option IDs, 1 to 50. A first-level option includes everything under it |
| Range | `age` (18 to 100), `heightCm` (120 to 230) | `min`, `max` |
| Comparing | `livingArrangement`, `relocation`, `futureChildren`, `partnerCareer`, `existingChildren`, `familyRole`, `marriageTimeline` | Only `level`. M4 compares both people's own answers. `existingChildren` uses `acceptPartnerWithChildren` |

## Data and transaction behaviour

New table `preferences`: candidate, field, level, values, minimum, maximum. One row per candidate and field.

## Authorization behaviour

As in M2-01.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `level`: "This can only be Preferred." |
| AC-5, AC-8, unknown or empty values | `400` | Field `values`: "Please choose from the options." |
| AC-6 | `409` | "Please answer this question about yourself first." |
| AC-7 | `400` | Field `min`: "Please enter a valid range." |
| AC-9 | `404` | "Not found." |

Everything else is as in M2-01.

## Observability behaviour

Log the cause of a `500`. Never log a preference.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1, AC-2, AC-6, AC-9 | HTTP with the local database | `internal/profiles` |
| AC-3 to AC-5, AC-7, AC-8 | The check alone, with a table of examples | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- A corrected gender also removes the hijab or beard preference, because AC-8 no longer allows it. Hijab and beard answers already work this way (M2-05).
- A value that is sent twice is saved once. Anything that the field doesn't need, such as `values` for an age, is ignored.
- A hidden option is refused, unless it is already in this preference (as in M2-02 and M2-03).
- An empty or unknown `level` gets "Please choose one of the options." M2-12 makes an empty level Preferred, and adds `maxMandatory` to the list.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2 | The endpoints did not exist (`404`) | pass |
| AC-3, AC-5, AC-7, AC-8 | Every wrong preference was accepted | pass |
| AC-4 | Passed at once with the code for AC-1 | pass |
| AC-6 | Accepted without her own answer, and kept after she emptied it | pass |
| AC-9 | Passed at once: the general `404` was already there | pass |
| Options must be in their list | Options from another list were accepted | pass |
| Corrected gender | The hijab or beard preference stayed | pass |
| Only a logged-in candidate | The endpoints did not exist (`404`) | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
