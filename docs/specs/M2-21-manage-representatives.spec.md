# M2-21: Manage representatives

Status: implemented

## Goal

A candidate adds up to 3 representatives, removes them, is told about their changes, and sees who did what (DEC-047, DEC-050).

## Non-goals

- A representative who adds another one: only the candidate can.
- A representative who leaves by themselves: the candidate removes them.
- The history of invitations and chats: M5-11 and M6.

## Acceptance criteria

- **AC-1:** Given Ali chooses "Assistant" for his mother, then he gets a one-time link to share, valid for 14 days.
- **AC-2:** Given his mother has a representative account with her name, when she opens the link and gives her relationship, then she waits. She has no access yet.
- **AC-3 (FR-ROL-022):** Given she waits, when Ali sees her name and confirms with one tap, then she has access at once.
- **AC-4 (AC-ROL-009):** Given Ali has 3, counting open links and people who wait, when he adds another, then it is refused. Also when two arrive at the same moment.
- **AC-5:** Given his mother already manages a profile, or the account is a candidate's, when she accepts, then it is refused and the link still works.
- **AC-6 (AC-ROL-003):** Given Ali removes Farhan, then Farhan's next request on the profile fails, and Farhan is notified. Removing also cancels an open link or a waiting person.
- **AC-7 (AC-ROL-004):** Given Farhan changes Ali's profession, then Ali is notified, and the history says that Farhan changed the profession, and when.
- **AC-8:** Given Farhan saves 8 sections in ten minutes, then the history has all changes, but Ali gets one notification an hour at most.
- **AC-9:** Given Ali or any active representative opens the history, then they see everyone's actions, also of people who were removed. Nobody can change or delete it.
- **AC-10:** Given a save changes nothing, then there is no history entry and no notification.

## Affected modules

`internal/accounts`, `internal/profiles` (the shared save function records changes), `internal/verification`, `internal/notify`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/profile/representatives` | `{ "role" }` | `201` `{ "id", "url", "expiresAt" }` |
| `POST /api/v1/profile/representatives/{id}/confirm` | none | `204` |
| `DELETE /api/v1/profile/representatives/{id}` | none | `204` |
| `GET /api/v1/profile/history?page=1` | none | `200` `{ "data": [entry], "meta" }`, newest first, 50 on a page |

- `POST /api/v1/links/view` answers `{ "kind": "representative", "candidateFirstName", "role" }`. `POST /api/v1/links/accept` then needs `relationship` instead of `agreed`. `decline` cancels the link.
- A representative now has a `status`: `invited`, `waiting` or `active`. `GET /api/v1/account` shows it to the representative too.
- An entry is `{ "at", "by": { "name", "isCandidate" }, "action", "fields": ["profession"] }`. `action`: `profile_changed`, `preferences_changed`, `photo_added`, `photo_removed`, `photos_reordered`, `id_document_changed`, `representative_invited`, `representative_added`, `representative_removed`, `role_changed`.
- Notifications: "There is an update to your profile." to Ali, "Someone is waiting for your confirmation." to Ali, and "Your access to a profile has changed." to Farhan.

## Data and transaction behaviour

- New table `profile_history`. It keeps which fields changed, not the old and new answers. An entry is saved in the same transaction as the change.
- Changes to privacy settings and the phone number are not in it, because representatives can read it.
- The candidate row is locked while counting to 3 (AC-4). Removed links stay in the table with an end time.

## Authorization behaviour

Adding, confirming and removing: only the candidate. History: the candidate and active representatives, for their own profile only.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-4 | `409` | "You can have up to 3 representatives. Please remove one first." |
| AC-5 | `409` | "Please use a representative account that doesn't manage a profile yet." |
| No name saved yet | `409` | "Please add your own name first." |
| Confirming someone who isn't waiting | `409` | "There is nothing to confirm." |
| A representative tries to add or remove | `403` | "Only the candidate can change this." |
| Someone else's representative | `404` | "Representative not found." |
| Farhan after removal | `409` | "There is no profile yet." |

## Observability behaviour

Log the cause of a `500`. Never log a name, link or changed field.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6, AC-9 | HTTP with the local database, fake Expo and email | `internal/accounts` |
| AC-7, AC-8, AC-10 | HTTP, over all profile sections | `internal/profiles` |
| Real use | Owner, with two accounts, from `ejaab-mobile` | By hand |

Decided while building:

- The candidate also needs a first name before they invite someone ("Please add your own name first."), because whoever opens the link must see who asks.
- A link that is over 14 days old disappears from the list and no longer counts for the 3.
- Someone who waits can't make a draft or accept another link, until they are removed.
- Someone who waits is also notified when they are removed. Confirming and changing a role send no notification, because the spec doesn't ask for it.
- "One notification an hour": a change within an hour of the last notification is only in the history. Nothing is sent later for it.
- The history starts with the draft, and also has corrections of the gender and date of birth. A new selfie is not in it.
- An entry about a representative doesn't say which one, because the contract has no place for it.
- The name in an entry is the person's name of today. It is empty for a candidate who has not saved a name yet.
- A new row in `profile_history` could make two changes by the same person block each other. The lock on the account is now a lighter one, which prevents that.

Results (2026-12-28):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-6 | The endpoints were empty: `200` with nothing in it | pass |
| AC-7 to AC-10 | Nothing was recorded, and nobody was notified | pass |
| Two changes by the same person at the same moment | With the old lock: `500` | pass |
| Migration | Up, down and up again on a local database, also with old rows | pass |
| Real use | Owner, with two accounts, from `ejaab-mobile` | not yet run |
