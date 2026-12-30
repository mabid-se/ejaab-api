# M4-14: Shortlist

Status: implemented

## Goal

The candidate and their representatives save interesting profiles in one shared list (DEC-046).

## Non-goals

- Notes, folders or several lists.
- Telling the other person, or telling the candidate about every new entry: the list shows who added it.

## Acceptance criteria

- **AC-1:** Given Ali saves Hafsa, then she is in his shortlist, the newest first.
- **AC-2:** Given his mother is an Assistant and saves Laiba, then Ali sees Laiba too, with his mother's name as the one who added her.
- **AC-3:** Given Farhan's permission "shortlist" is off, or he is a Wali, then he can't add or remove.
- **AC-4:** Given Ali saves the same person twice, then there is one entry, with the first date and person.
- **AC-5:** Given either of them removes Laiba, then she is gone for both.
- **AC-6:** Given Laiba hides her profile or blocks Ali, then she is not shown, and the app is not told why. If she becomes available again, she is back.
- **AC-7:** Given Ali marks someone as "Not interested", then she leaves the shortlist. Given he saves someone whom he marked before, then the mark is undone. The last choice counts.
- **AC-8:** Given a card or profile that he opens, then `shortlisted` says whether she is in the list.
- **AC-9:** Given Hafsa was shortlisted, then nothing tells her.

## Affected modules

`internal/matching`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `GET /api/v1/shortlist` | `200` `{ "data": [card with "addedBy", "addedAt"], "meta" }`, 20 to a page |
| `PUT /api/v1/candidates/{id}/shortlist` | `204` |
| `DELETE /api/v1/candidates/{id}/shortlist` | `204`, also if she was not in it |

Normal cards and `GET /api/v1/candidates/{id}` get `shortlisted`. `addedBy` is the name of a representative, or `null` for the candidate.

## Data and transaction behaviour

New table `shortlist`: candidate, saved candidate, which account added it, when. AC-7 changes both tables in one transaction.

## Authorization behaviour

Verified users. A representative needs `browse` to read the list, and `shortlist` to change it.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Saving someone he can't open | `404` | "This profile is no longer available to you." |
| Not verified | `403` | As in M3-12 |
| AC-3 | `403` | "You do not have permission to do this." |
| Photo storage does not answer | `503` | As in M2-13 |

## Observability behaviour

Log the cause of a `500`. Never log who saved whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database | `internal/matching` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-6, AC-9 | `200` instead of `204`, and no list | pass |
| AC-7 | She was in both lists | pass |
| AC-8 | No `shortlisted` in the answer | pass |

Decided while building:

- Undoing "Not interested" doesn't put someone back in the shortlist.
- Saving someone and marking them as "Not interested" at the same moment wait for each other, so nobody is ever in both lists.
- An entry that is removed is really deleted, as with "Selected users" (M4-04): there is no history of it.
- The name of a representative stays in the list after their access ended.
