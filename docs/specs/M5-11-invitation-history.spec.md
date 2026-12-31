# M5-11: Invitation history

Status: implemented

Built after M5-03, so every later action is recorded from the start.

## Goal

The candidate and their representatives see who did what with invitations and connections, and nothing is ever lost (DEC-017, DEC-050).

## Non-goals

- Changes to the profile: M2-21 has its own history. Chats: M6.
- A screen for admins: M7. Retention periods: M7-10.

## Acceptance criteria

- **AC-1:** Given Farhan invites Hafsa for Ali, then Ali's history says that Farhan sent it, to whom and when.
- **AC-2:** Given Hafsa opens her own history, then she sees that she received it.
- **AC-3:** Given an invitation changes its status, then the change is saved with the old and new status, who did it and when, in the same transaction.
- **AC-4:** Given the other side rejects, blocks, hides or ends, then Ali's history doesn't show it, not even as a new entry without a reason.
- **AC-5:** Given Hafsa is not available to Ali any more, then his old entries stay, but without her name.
- **AC-6:** Given Farhan is removed as a representative, then his actions stay in Ali's history, with his name.
- **AC-7:** Given anyone, then no endpoint changes or deletes history.
- **AC-8:** Given Farhan opens the history, then he sees Ali's invitations and connections, but not whom Ali blocked or hid from. Only Ali sees those.
- **AC-9:** Given invitations that were sent before this slice, then they are in the history too.

## Affected modules

`internal/invitations`, one migration, `openapi.yaml`. No new dependency.

## API contract

`GET /api/v1/invitations/history?page=1` gives `200` `{ "data": [entry], "meta" }`, newest first, 50 to a page.

- An entry is `{ "at", "action", "by", "candidate" }`.
- `by` is `{ "name", "isCandidate" }`, or `null` when the other side or the system did it.
- `candidate` is `{ "id", "firstName" }` of the other person, or `null` (AC-5).
- `action`: `invitation_sent`, `invitation_received`. Later slices add `invitation_accepted`, `invitation_rejected`, `invitation_withdrawn` (M5-04), `connection_ended`, `blocked`, `unblocked`, `hidden_from`, `shown_to` (M5-08), `invitation_closed` (M5-10) and `invitation_expired` (M5-07). All are in the contract from the start.

## Data and transaction behaviour

- New table `invitation_events`: invitation, old and new status, which account did it (empty for the system), when. The API only adds and reads rows.
- Blocks, hides and ended connections come from `relationship_events` (M4-02), which also keeps everything.

## Authorization behaviour

The candidate, and representatives with `send_invitations`. Both verified, as in M5-01.

## Error behaviour

As in M5-01.

## Observability behaviour

Log the cause of a `500`. Never log an entry.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database; made-up rows for the later actions | `internal/invitations` |
| AC-9 | Migration with old rows | By hand |
| Real use | Owner, from `ejaab-mobile` | By hand |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2, AC-6 | `404`, no such endpoint | pass |
| AC-3 to AC-5, AC-7, AC-8 | Passed at once, because the view was written as a whole. With the rule for AC-4, AC-5 or AC-8 broken on purpose, a test failed | pass |
| AC-9 | Not run before the migration | pass, by hand: up with an old invitation, down, and up again |

Decided while building:

- What each side may read is in one view, `invitation_history`, also for the actions of the later slices.
- Blocked, unblocked, hidden from and shown to keep the name of the other person, because only the candidate sees them, and the list of blocked people shows it too (M5-08). All other entries follow AC-5.
- `invitation_closed` is only in the history of the person who found their match.
- An accepted invitation is in both histories. An expired one too, with `by` as `null`.
- `relationship_events` got `undone_account_id`, because a representative's invitation can undo a hide (M5-05). Without it, the history would name the wrong person.
