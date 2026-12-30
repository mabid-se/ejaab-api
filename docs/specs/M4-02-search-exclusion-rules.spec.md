# M4-02: Search exclusion rules

Status: implemented

## Goal

Search never shows people who must not find each other. The rule is in one place, and profile view, recommendations and shortlist use it too (DEC-015, DEC-016, DEC-057, DEC-059).

## Non-goals

- The buttons: "Not interested" is M4-12. Block, hide, reject, end, "Hide my profile" and "Found my match" are M5. Until then the tests use made-up rows.
- Deactivated and banned accounts: M7.

## Acceptance criteria

- **AC-1:** Given Ali blocked Hafsa or she blocked him, then neither finds the other.
- **AC-2:** Given Hafsa hid herself from Ali, rejected him or ended their connection, then Ali doesn't find her, but she still finds him.
- **AC-3:** Given Ali marked Hafsa as "Not interested", then he doesn't find her, but she still finds him.
- **AC-4:** Given one of these is undone, then only the ones that still count decide.
- **AC-5:** Given Hafsa's profile is `hidden` or `found_match`, then nobody finds her. She can still search herself.
- **AC-6:** Given someone is left out, then the results and the total don't show that anybody is missing.
- **AC-7:** Given Farhan searches for Ali, then Ali's exclusions count.

## Affected modules

`internal/matching`, one migration. No endpoint and no new dependency.

## API contract

Not applicable: `POST /api/v1/search` only returns fewer people.

## Data and transaction behaviour

- New table `relationship_events`: who did it (candidate), to whom (candidate), kind, which account acted, when, and when it was undone. Undoing never deletes the row (DEC-017).
- Kinds: `blocked`, `hidden_from`, `rejected`, `connection_ended`, `not_interested`.
- New column `candidates.profile_visibility`: `discoverable` at first, `hidden` or `found_match`. The view `discoverable_candidates` now checks it too.
- One saved query (a view) lists who can't find whom. Everything in M4 reads it, and M5 only adds rows.

## Authorization behaviour

As in M4-01.

## Error behaviour

Not applicable: nobody is told that someone was left out.

## Observability behaviour

Nothing new. Never log who excluded whom.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-3 | HTTP with made-up rows: every kind, in both directions | `internal/matching` |
| AC-4 to AC-7 | HTTP with made-up rows | `internal/matching` |
| Migration | Up, down and up again on a local database | By hand |
| Real use | With the buttons, in M4-12 and M5 | By hand |

Results (2026-12-30):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-7 | Excluded and hidden people were still found and counted | pass |
| Migration | Up, down and up again, by the test in `internal/testdb` | pass |
| Real use | With the buttons, in M4-12 and M5 | not yet run |

Decided while building:

- The view is called `exclusions`. It also gives the kind, because M4-04 must still open a profile that the viewer marked as "Not interested".
- The same kind between the same two people can count only once at a time. After it is undone, it can happen again.
- `discoverable` in `GET /api/v1/profile/review` and in the user lookup of the admins is now `false` too for a profile that is `hidden` or `found_match`.
