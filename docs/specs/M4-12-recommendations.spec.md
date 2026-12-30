# M4-12: Recommendations and "Not interested"

Status: implemented

## Goal

A user opens today's recommendations with explanations, and can remove a person with "Not interested", which can be undone (DEC-059, DEC-100).

## Non-goals

- A new person in place of a removed one: the next set comes tomorrow.
- Telling anyone that they were marked.

## Acceptance criteria

- **AC-1:** Given Ali's set was made tonight, when he opens it, then he sees the cards in order, each with its explanation (M4-09), and no score.
- **AC-2:** Given he has no set for today, for example because he was approved this morning, then it is made when he opens it. Two requests at the same moment give the same set.
- **AC-3:** Given Hafsa hid her profile, blocked him, or changed an answer so that they no longer pass each other's Mandatory preferences, then she is gone from his set at once.
- **AC-4:** Given he marks Hafsa as "Not interested", then she is gone from his recommendations and search. She is not told and can still find him.
- **AC-5:** Given he opens his "Not interested" list and undoes it, then she can appear again.
- **AC-6:** Given Farhan may shortlist for Ali, then he can mark and undo too. The list shows Ali who did it.
- **AC-7:** Given he marks her twice, then there is one entry.
- **AC-8:** Given Ali is not verified, then he is asked to verify. Given he is verified but not approved yet, then the list is empty, and `profileNotLive` is true, so that the app can explain it.

## Affected modules

`internal/matching`, `openapi.yaml`. No migration and no new dependency.

## API contract

| Method and path | Success |
| --- | --- |
| `GET /api/v1/recommendations` | `200` `{ "data": [card with "explanation"], "profileNotLive", "meta" }` |
| `PUT /api/v1/candidates/{id}/not-interested` | `204` |
| `DELETE /api/v1/candidates/{id}/not-interested` | `204`, also if there was none |
| `GET /api/v1/not-interested` | `200` `{ "data": [card with "markedBy", "markedAt"], "meta" }`, 20 to a page |

`markedBy` is the name of a representative, or `null` for the candidate.

## Data and transaction behaviour

- "Not interested" is a row in `relationship_events` (M4-02). Undoing keeps the row.
- The set is checked again each time it is opened (AC-3).
- People who are no longer available are not shown in the "Not interested" list.

## Authorization behaviour

Verified users. A representative needs `browse` to read, and `shortlist` to mark or undo.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Marking someone he can't open | `404` | "This profile is no longer available to you." |
| Not verified | `403` | As in M3-12 |
| No permission | `403` | "You do not have permission to do this." |
| Photo storage does not answer | `503` | As in M2-13 |

## Observability behaviour

Log the cause of a `500`. Never log who marked whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database; AC-2 sends two together | `internal/matching` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided by the owner on 2026-12-30: "Not interested" is for the candidate and for representatives who may shortlist, and the list shows who did it.

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-3, AC-8 | An empty answer instead of the list | pass |
| AC-4 to AC-7 | `200` instead of `204`, and no list | pass |

Decided while building:

- `profileNotLive` is true whenever the user's own profile can't be found by others: not approved yet, or hidden. Such a user gets no set (M4-11).
- A set is for one day in Pakistan. Whoever opens the list between midnight and 03:00 gets the new set then, and the job skips them.
- Opening the list checks the exclusions, the profile and the Mandatory preferences again, but not the minimum score. An empty place is not filled until the next day.
- Two requests, or a request and the job, wait for each other when they make the same set.
- If a representative and the candidate both mark someone, the first one stays the one who did it.
