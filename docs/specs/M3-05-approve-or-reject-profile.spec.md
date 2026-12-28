# M3-05: Approve or reject a profile

Status: implemented

## Goal

A moderator decides about a profile. It becomes discoverable only when identity and profile have both passed (DEC-011).

## Non-goals

- Search itself: M4. Hiding a profile and "Found my match": M5-09 and M5-10. Deactivated and banned accounts: M7.
- Taking an approval back later: M7-03.

## Acceptance criteria

- **AC-1:** Given Hafsa is verified, when Omar approves her profile, then it is `approved` and discoverable, and she is notified.
- **AC-2 (AC-PRF-010):** Given Ali's text asks for "a fair girl, Rajput family only", when Omar rejects with `text_caste_or_complexion`, then Ali sees that reason and Omar's note.
- **AC-3:** Given Ali was rejected, when he corrects the text and submits, then only the profile review starts again. His identity stays `verified`.
- **AC-4:** Given Ali changes a photo while Omar is looking, when Omar approves, then it is refused, and Omar must look again.
- **AC-5:** Given a profile is only verified, or only approved, or its account is deleted, then it is not discoverable.
- **AC-6:** Given two moderators decide at the same moment, then the first one counts and the second gets `409`.
- **AC-7:** Given Omar decides, then the audit log has it. If the entry can't be saved, nothing changes.
- **AC-8:** Given a profile is approved, when its main photo or a needed answer is removed, then that is refused, so a live profile stays complete.

## Affected modules

`internal/admin`, `internal/verification`, `internal/profiles`, one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/admin/profile-reviews/{id}/approve` | `{ "version" }` | `204` |
| `POST /api/v1/admin/profile-reviews/{id}/reject` | `{ "reasons": [], "note" }` | `204` |

- `reasons`, at least one: `photo_not_you`, `photo_face_unclear`, `photo_not_allowed`, `text_contact_details`, `text_caste_or_complexion`, `text_not_allowed`, `other`.
- `note`: up to 500 characters, shown to the user. Needed for `other`.
- `GET /api/v1/profile/review`: `profile` also gets `reasons` and `note`, and there is a new `discoverable`.

## Data and transaction behaviour

- `profile_reviews` gets the reasons, note, admin and decision time.
- One database view, `discoverable_candidates`, holds the rule from AC-5. M4 reads it, and M5 and M7 extend it, so the rule is in one place. A view is a saved query that can be read like a table.
- New audit actions: `profile_approved`, `profile_rejected`. The target is the candidate's ID.

## Authorization behaviour

Needs `review_profiles`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-4 | `409` | "This profile has changed. Please look at it again." |
| AC-6 | `409` | "This was already decided." |
| AC-8, main photo | `409` | "Please choose another main photo first." |
| AC-8, only photo | `409` | "Your profile needs at least one photo." |
| No reason, or `other` without a note | `400` | Names the field |

Needed answers can't be emptied today either: each section already refuses that, except marital status and sect. Those two get field errors: "This is needed while your profile is live."

## Observability behaviour

Log the cause of a `500`. Never log a reason, note or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-6, AC-7 | HTTP with the local database and a fake R2, Expo and email service | `internal/admin` |
| AC-5 | The view with every combination of statuses | `internal/verification` |
| AC-8 | HTTP | `internal/profiles` |
| Real use | Owner, with a phone and the dashboard | By hand |

Decided while building:

- A candidate can empty an answer or remove a photo while the profile waits. Approving such a profile is refused with `409` "This profile is not complete. Please reject it.", so a live profile is always complete (AC-8).
- A review that is not in the queue, for example because the identity is not verified, gives `404` "Review not found.", as in M3-04.
- The view counts a profile only if its candidate has an account, so a draft is never discoverable.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1, AC-2 (deciding), AC-4, AC-6, AC-7 | The endpoints did not exist (404) | pass |
| AC-2 (what Ali sees), AC-3 | No reasons or note, and "There is nothing to submit." | pass |
| AC-5 | Passed at once: the view came with the migration | pass |
| AC-8 | The photo was removed and the answers emptied (204) | pass |
| Real use | Owner, with a phone and the dashboard | not yet run |
