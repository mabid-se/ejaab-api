# M5-05: Effects of a rejection

Status: implemented

## Goal

A rejected person no longer finds the one who rejected them, and never learns why. The one who rejected may still invite them (DEC-015).

## Non-goals

- A list of rejected people, or undoing a rejection without an invitation.

## Acceptance criteria

- **AC-1 (AC-INV-001):** Given Ali invited Hafsa, Laiba and Shanza, Hafsa and Laiba accept and Shanza rejects, then he is connected with the first two, and Shanza is gone from his search, recommendations, close matches and shortlist.
- **AC-2 (AC-INV-002):** Given he opens an old link to Shanza, then he gets the same answer as for a hidden, blocked, deleted or unknown profile.
- **AC-3:** Given his sent list, then the invitation to Shanza is `unavailable`, exactly like one to somebody who hid her profile.
- **AC-4:** Given he tries to withdraw it or to invite her again, then he gets the same "no longer available" message as for a hidden profile.
- **AC-5:** Given Shanza rejected Ali, then she still finds him.
- **AC-6 (AC-INV-003):** Given she invites him later, then it arrives normally, he can open her profile again, and her rejection no longer counts. That stays so if she withdraws.
- **AC-7:** Given she is available to him again, then the old rejected invitation is no longer in his sent list.
- **AC-8:** Given Hafsa marked Ali as "Not interested", and then invites him or accepts his invitation, then that mark is undone. The last choice counts.

## Affected modules

`internal/invitations`. No migration, no new endpoint and no new dependency.

## API contract

Not applicable: `unavailable` is already in M5-01.

## Data and transaction behaviour

- Rejecting also adds a `rejected` row to `relationship_events`, in the same transaction. The view `exclusions` (M4-02) does the rest.
- Sending an invitation undoes the sender's own `rejected`, `connection_ended`, `hidden_from` and `not_interested` rows about that person. The rows stay as history. A block must be undone by hand first.

## Authorization behaviour

As in M5-04.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-2, AC-4 | `404` | "This profile is no longer available to you." |

## Observability behaviour

Never log that someone was rejected.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | HTTP with the local database. AC-2 to AC-4 compare the whole answer with that for a hidden profile | `internal/invitations` |
| Real use | Owner, with accounts for Ali and Shanza, from `ejaab-mobile` | By hand |

Results (2027-01-01):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Whoever rejected him was still in all four lists | pass |
| AC-2 to AC-4 | Her profile opened, a new invitation was sent, and `409` for withdrawing | pass, the same answers as for a hidden profile |
| AC-5 | Passed from the start: the rule works one way | pass |
| AC-6, AC-7 | He still didn't find her, and the old invitation stayed in his list | pass |
| AC-8 | The mark stayed | pass, for inviting and for accepting |

Decided while building:

- A rejected invitation stays in the sent list as `unavailable` only while that rejection counts. After a second rejection, only the newest one is there.
- An invitation that is refused, for example because of the daily limit, undoes nothing.
- If somebody withdraws at the same moment as the other one rejects, they get "no longer available" (AC-4) and not "can no longer be changed" (M5-04).
- Accepting only undoes "Not interested" of the one who accepts. If the sender marked the other person after inviting them, that mark stays.
