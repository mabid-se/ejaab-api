# M2-17: A representative drafts a profile

Status: implemented

## Goal

A representative, such as a father, creates and fills in a draft profile for a candidate (DEC-046, DEC-048, UF-02).

## Non-goals

- The candidate's consent: M2-19. Other roles and permissions: M2-20. Several representatives: M2-21.
- Several candidates for one representative: M15-01 (DEC-131). Until then the limit is one.
- The representative's own ID check: M3-08.
- Deleting cancelled drafts for good after 1 year: the retention job in M7-10.

## Acceptance criteria

Farhan is a representative. Ali is his son.

- **AC-1:** Given Farhan has saved his own name, when he sends Ali's name, gender, date of birth, country and "Father", then a draft exists, and Farhan is its Full manager.
- **AC-2:** Given the draft exists, then Farhan can use every section, preferences and photos (M2-01 to M2-13), and they change Ali's profile.
- **AC-3:** Given Ali is under 18, or his country is not open, then no draft is created (DEC-068, DEC-174).
- **AC-4:** Given Farhan has not saved his own name, or already manages a candidate, when he creates a draft, then it is refused. Also when two arrive at the same moment.
- **AC-5:** Given Farhan made a mistake in gender, date of birth or relationship, then he can correct it until Ali joins. After that, only Ali can.
- **AC-6:** Given Farhan opens or changes privacy settings or the phone number (M2-11, M2-14, M2-15, M2-25), then he gets `403`. Only the candidate decides these.
- **AC-7:** Given Ali has not joined yet, when Farhan cancels the draft, then it is hidden: nobody can open or change it in the apps, and its consent link stops working. He can start a new one.
- **AC-8 (AC-ROL-005):** Given Ali has joined, when Farhan tries to delete the profile, then it is refused.
- **AC-9:** Given Bilal is another representative, then he can't see or change Ali's draft.
- **AC-10:** Given Farhan has saved his name, when he tries to become a candidate, then it is refused.

## Affected modules

`internal/accounts`, `internal/profiles` (the shared function from M2-01 now also finds the represented candidate), one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `PUT /api/v1/representative` | `{ "firstName", "lastName" }` | `204` |
| `POST /api/v1/representative/candidate` | `{ "firstName", "lastName", "gender", "dateOfBirth", "country", "relationship" }` | `201`, no body |
| `PATCH /api/v1/representative/candidate` | Any of `{ "gender", "dateOfBirth", "relationship" }` | `204` |
| `DELETE /api/v1/representative/candidate` | none | `204` |
| `GET /api/v1/account` | none | Adds `representative` |

- `representative` is `null`, or `{ "firstName", "lastName", "candidate" }`. `candidate` is `null`, or `{ "firstName", "relationship", "role", "consentStatus" }`. Here `consentStatus` is always `waiting`.
- `relationship`: `father`, `mother`, `brother`, `sister`, `uncle`, `aunt`, `grandparent`, `guardian`, `other_relative`, `friend`.
- `/api/v1/profile` stays the same for everyone: the API finds the right candidate from the token.

## Data and transaction behaviour

- `candidates.account_id` can now be empty: a draft has no login yet.
- New tables `representatives` (account, name) and `representative_links` (candidate, account, relationship, role, status, times). The database allows one active candidate per representative.
- Cancelling is a soft delete: `candidates` gets a deleted time, and the link to Farhan ends. The profile, photos and ID images are kept for 1 year, then deleted for good by M7-10 (owner, 2026-12-27).

## Authorization behaviour

Only accounts of the type `representative`, for their own candidate. No candidate ID is accepted.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3, wrong fields | `400` | As in M1-11, M1-12 and M2-01 |
| AC-4, no name | `409` | "Please add your own name first." |
| AC-4, already one | `409` | "You already manage a profile." |
| AC-5, AC-8 | `409` | "Only the candidate can do this now." |
| AC-6 | `403` | "Only the candidate can change this." |
| AC-10 | `409` | "You can't change this after adding your details." |
| Not a representative | `409` | "Only a representative can do this." |

## Observability behaviour

Log the cause of a `500`. Never log a name or relationship.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1, AC-3 to AC-5, AC-7 to AC-10 | HTTP with the local database | `internal/accounts` |
| AC-2, AC-6, AC-9 | HTTP, over all profile endpoints | `internal/profiles` |
| Real use | Owner, from `ejaab-mobile` | By hand |

Decided while building:

- `openapi.yaml` already describes the whole milestone. `GET /api/v1/account` gives `permissions` from M2-20 and `status` from M2-21, not yet now.
- A cancelled draft gets `candidates.deleted_at`, and its link gets the status `ended`. M2-19 must refuse a consent link when `deleted_at` is set.
- A representative who manages no profile gets `409` "There is no profile yet." on the privacy settings, and `403` when they manage one.
- `403` comes before every other problem, also when WhatsApp is not set up (it was `503` first).
- Undoing the migration stops with an error while there are drafts, so they are never deleted by accident.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-3 to AC-5, AC-7, AC-8, AC-10 | The endpoints were empty: `200` with nothing in it | pass |
| AC-2, AC-6, AC-9 | `409` "There is no profile yet." for the representative | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
