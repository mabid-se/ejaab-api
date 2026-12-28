# M3-04: Profile approval queue

Status: implemented

## Goal

A moderator sees everything needed to judge a profile: photos next to the selfie, and texts with suspicious parts pointed out (DEC-011, DEC-073, DEC-120).

## Non-goals

- Approving and rejecting: M3-05. Checks after approval: M3-07.
- Comparing faces by computer. The moderator does it.
- Changing the word list in the dashboard. It is in the code.

## Acceptance criteria

Omar is a Moderator. Bilal is a Verification Officer.

- **AC-1:** Given Hafsa submitted but her identity is not verified yet, then her profile is not in the queue. When she is verified, it is. So nobody reviews a profile of an unproven person.
- **AC-2:** Given two profiles are waiting, then the oldest is first.
- **AC-3:** Given Omar opens Hafsa's profile, then he sees all her photos, the verified selfie and all her answers, but no ID image, date of birth or phone number.
- **AC-4:** Given he opened it, then the audit log says that he viewed her selfie. If that can't be saved, he sees nothing.
- **AC-5 (AC-PRF-010):** Given a text says "Looking for a fair girl, Rajput family only", then it is flagged. "We are a Syed family from Multan" under "About my family" is not.
- **AC-6:** Given a text says "I am a fair and honest person", then it is not flagged.
- **AC-7:** Given Bilal or a Support user tries this, then they get `403`.

## Affected modules

`internal/admin`, `internal/profiles` (the word check), `openapi.yaml`. No migration and no new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/admin/profile-reviews?page=1` | none | `200` `{ "data": [{ "id", "kind", "name", "submittedAt" }], "meta" }`, 50 on a page |
| `GET /api/v1/admin/profile-reviews/{id}` | none | `200` `{ "id", "kind", "candidateId", "version", "selfieUrl", "photos": [{ "id", "url" }], "profile", "flags": [{ "field", "rule", "text" }] }` |

- `profile` has the same form as `GET /api/v1/profile`. `rule`: `complexion` or `caste`. `text` is the part that was found.
- `version` changes when anything on this screen changes. M3-05 uses it.

## Data and transaction behaviour

The word check covers "About me", "About my family", "What I'm looking for" and the job title. Capitals make no difference. It only points things out, so a mistake costs little. Khan and Malik are left out on purpose, because they are very common names.

| Rule | Flagged |
| --- | --- |
| Complexion | Always: complexion, skin colour, white skin, wheatish, dusky, gora, gori, goray, gori rangat, sanwla, sanwli, saaf rang, گورا, گوری, سانولا, سانولی, رنگت |
| Complexion | "fair" directly before girl, boy, bride, groom, wife, husband, partner, woman, man, lady, skin or colour |
| Caste, in "What I'm looking for" | Any word from the list: caste, biradari, zaat, ذات, برادری, Rajput, Rajpoot, Syed, Sayyid, Sayed, Arain, Jatt, Jutt, Jat, Butt, Sheikh, Shaikh, Mughal, Mughul, Kamboh, Pathan, Awan, Gujjar, Qureshi, Ansari, Memon |
| Caste, in the other texts | A word from that list in the same sentence as only, must, same, within, sirf or صرف |

`version` is a fingerprint of the shown answers and photos. Nothing is stored for it. New audit action: `selfie_viewed`.

## Authorization behaviour

Needs `review_profiles`. This lets moderators see a selfie, but never an ID document (DEC-104).

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Unknown, or already decided | `404` | "Review not found." |
| R2 is not set up or doesn't answer | `503` | "This is not available right now. Please try again." |

## Observability behaviour

Never log a text, link or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-4, AC-7 | HTTP with the local database and a fake R2 server | `internal/admin` |
| AC-5, AC-6 | A table of example texts, also in Urdu | `internal/profiles` |
| Real use | Owner, from `ejaab-admin` | By hand |

Decided by the owner on 2026-12-29: The moderator reviews a profile only after the ID check. Moderators see the selfie, never the ID, and each view is logged. The word list above is agreed.

Decided while building:

- A review can only be opened while it is in the queue. Before the identity is verified, and after the profile is deleted, the answer is also "Review not found."
- The answer also has `edit`, which is always `null` until M3-07, as `openapi.yaml` says.
- A line break ends a sentence too, and only whole words count, exactly as in the list: "girls" or "color" are not found.

Results (2026-12-29):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-4, AC-7 | The endpoints did not exist (404) | pass |
| AC-5 | Nothing was flagged | pass |
| AC-6 | Passed at once, because nothing was flagged yet | pass |
| Real use | Owner, from `ejaab-admin` | not yet run |
