# M2-13: Photo upload

Status: implemented

## Goal

A candidate adds, orders and removes profile photos. They are stored privately in Cloudflare R2 (DEC-147, DEC-091).

## Non-goals

- Checking that a photo shows the candidate, or is decent: M3-04 and M3-07.
- Who sees which photo: M2-14. The blurred copy that others see: M4-03.
- Deleting the files of removed photos: the retention job in M7-10.

## Acceptance criteria

- **AC-1:** Given Hafsa sends a JPEG photo, when she opens her photos, then she gets a link that shows it. The link stops working after 15 minutes.
- **AC-2:** Given the phone saved the place and time inside the photo, then the stored file no longer has them.
- **AC-3:** Given a file is not a JPEG, is over 3 MB, or has a side under 400 or over 4096 pixels, then it is refused and nothing is stored.
- **AC-4:** Given Hafsa has 16 photos, when she adds another, then it is refused. Also when two arrive at the same moment. Admins can change the 16.
- **AC-5:** Given she changes the order, then the first photo is her main photo. The order must name each of her photos once.
- **AC-6:** Given she removes a photo, then it is gone from her profile, and the others keep their order.
- **AC-7 (AC-PRF-011):** Given she has no photo, then `missing` lists `photo`, so M3-01 can refuse to submit the profile.
- **AC-8:** Given Ali uses the ID of Hafsa's photo, then he gets `404`.
- **AC-9:** Given R2 is not set up or doesn't answer, when she uploads, then she gets a "try again" error and nothing is saved. Everything else works.
- **AC-10:** Given she uploads 30 photos in 24 hours, counting removed ones, then the next one is refused.

## Affected modules

- New folder `internal/storage`: save a file and make a link. `internal/profiles`, `internal/settings`, `internal/config`, `.env.example`, one migration, `openapi.yaml`.
- The setup guide `docs/R2_SETUP.md` exists already. Correct it if the build shows something else. The buckets are in the EU, so the API uses the address `https://<account ID>.eu.r2.cloudflarestorage.com`.
- New setting `max_photos` = 16 (1 to 20). New optional variables: `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_PHOTOS_BUCKET`.

New dependency, approved by the owner on 2026-12-27: **`aws-sdk-go-v2`** (`service/s3` and `credentials`). R2 speaks the same language as Amazon's storage, and Cloudflare's own Go example uses this library. Signing requests ourselves would be risky.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/profile/photos` | none | `200` `{ "data": [{ "id", "url" }], "meta" }`, main photo first |
| `POST /api/v1/profile/photos` | The photo itself, `Content-Type: image/jpeg` | `201` `{ "id", "url" }` |
| `PUT /api/v1/profile/photos/order` | `{ "ids": [] }` | `204` |
| `DELETE /api/v1/profile/photos/{id}` | none | `204` |

The app turns every picture into an upright JPEG, at most 2048 pixels, before sending it. Such a photo is normally about 1 MB, so users rarely meet the 3 MB limit.

## Data and transaction behaviour

- New table `photos`: ID, candidate, position, created time, removed time. The file name in R2 is the random ID, never a person's name.
- The server opens the picture and saves it again, which removes hidden data. The file is stored first, then the row, so a row never points to a missing file.

## Authorization behaviour

As in M2-01. The buckets are private: only links signed by the API work.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-3 | `400` | Field `photo`: "Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high." |
| AC-4 | `409` | "You can have up to 16 photos. Please remove one first." (with the real limit) |
| AC-5 | `400` | Field `ids`: "Please list each photo once." |
| AC-8 | `404` | "Photo not found." |
| AC-9 | `503` | "Photos are not available right now. Please try again." |
| AC-10 | `429` | "Too many photos today. Please try again tomorrow." |

## Observability behaviour

Log why storage failed. Never log a link, because it opens the photo.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP with the local database and a fake R2 server | `internal/profiles` |
| Real R2 | Owner, after the setup: add, see and remove a photo | By hand |

Decided while building:

- 3 MB is 3 x 1024 x 1024 bytes.
- The 30 photos a day are checked before the 16, so nobody removes a photo to make room and then still can't add one.
- The limits are checked before and after storing. If another photo took the last place meanwhile, the stored file is deleted again.
- The server opens one picture at a time, because a big one can need 200 MB of memory for a moment.
- Without R2, the list still works for someone without photos. With photos it is `503`, because no links can be made.
- `openapi.yaml` already shows `visibility` on each photo. The API sends it from M2-14 on.
- Found and fixed: if a limit is missing from the settings, the answer was "There is no profile yet." It is now `500`, also for the Mandatory limit of M2-12.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Written together with the code, so it never failed | pass |
| AC-2 | The hidden data was still in the file | pass |
| AC-3 | Every wrong file was stored | pass |
| AC-4 | A 17th photo was accepted, and both at the same moment; admins had no `max_photos` | pass |
| AC-5, AC-6, AC-8 | The endpoints did nothing yet | pass |
| AC-7 | `photo` was not in `missing` | pass |
| AC-9 | Passed at once: AC-1's code already did it | pass |
| AC-10 | Photo 31 was accepted | pass |
| A missing limit is a `500` | "There is no profile yet." | pass |
| Migrations | Up, down and up again on a local database | pass |
| Real R2 | Owner, step 5 of `docs/R2_SETUP.md` | not yet run |
