# M3-07: Automatic checks of edits

Status: approved

## Goal

On an approved profile, clean new photos and texts go live at once. Suspicious ones wait for a moderator while the old version stays live (DEC-177).

## Non-goals

- The main photo: M3-10. Name, gender and date of birth: M3-10.
- Profiles that are not approved yet: a moderator sees everything anyway.
- Rejecting a photo automatically. A person always decides.

## Acceptance criteria

- **AC-1 (AC-PRF-015):** Given Ali fixes a typo in "About me" and nothing is found, then it is live at once.
- **AC-2:** Given he writes "only Rajput" in "What I'm looking for", then the new text waits, the old one stays live, and he sees that it waits.
- **AC-3 (AC-PRF-014):** Given the model gives his new photo 0.2 or more, then only he and his representatives see it until a moderator approves it. The rest stays live.
- **AC-4:** Given the model doesn't answer, then the photo waits for a moderator too.
- **AC-5:** Given a text waits, when he saves another text, then the new one replaces it. If the new one is clean, it goes live and nothing waits any more.
- **AC-6:** Given a photo waits, then it can't become the main photo. If he removes it, it leaves the queue.
- **AC-7:** Given Omar approves an edit, then it goes live. If he rejects it, the text is dropped or the photo removed, and Ali sees the reason. Ali is notified both times.
- **AC-8:** Given he saves a section without changing a waiting text's live version, then the waiting one stays.

## Affected modules

`internal/profiles`, `internal/admin`, `internal/verification`, one migration, `openapi.yaml`. Uses `internal/imagemodel` from M3-06 and the word check from M3-04. No new dependency.

## API contract

- `GET /api/v1/profile` gets `textsInReview`: the waiting texts, such as `{ "aboutMe": "…" }`. It covers the three texts and `jobTitle`. The section itself shows what is live.
- `Photo` gets `status`: `live` or `in_review`.
- `rejectedEdits` (M3-10) now also has photos and texts.
- The queue of M3-04 gets the kinds `photo` and `text`. Such a review has the new photo or text, the selfie, and for a text also the live one. The decisions are the endpoints of M3-05.
- Saving still answers `204`, so the apps read the section again to see if something waits.

## Data and transaction behaviour

- `profile_reviews` gets the photo ID, or the field and new text. `photos` gets a status, and existing photos are `live`.
- The model is asked before the database transaction starts, so a slow model never blocks the profile.
- The history has an edit when it is saved, not when it goes live, so the candidate hears at once what a representative changed (M2-21).
- Edits are in the queue also when the identity has expired. Only a new profile waits for the identity check (AC-1 of M3-04).
- M4 may only show photos with the status `live`.

## Authorization behaviour

Saving is as in M2-04 and M2-13. Deciding needs `review_profiles`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-6 | `409` | "We are still checking this photo." |

Contact details are still refused at once (M2-04).

## Observability behaviour

Log how often the model fails. Never log a score, text or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-6, AC-8 | HTTP with the local database, a fake R2 and a fake model | `internal/profiles` |
| AC-7 | HTTP | `internal/admin` |
| Real use | Owner, with the real container | By hand |

Decided by the owner on 2026-12-29: A photo with 0.2 or more waits, and so does every photo while the model is off. The 0.2 is one constant in the code, to adjust after testing.
