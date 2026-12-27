# M2-18: ID document and selfie

Status: implemented

## Goal

The app sends pictures of the candidate's ID document and a live selfie. They are stored apart from photos, with the strictest access (DEC-096, DEC-097, DEC-104).

## Non-goals

- Submitting, reviewing and matching the face: M3. An admin who looks at these images: M3-02.
- A representative's own ID: M3-08.
- Proving that the selfie is live. The app only allows the camera, and an officer looks at it. The API can't check this.

## Acceptance criteria

- **AC-1:** Given Ali chooses "national ID card" and "Pakistan" and sends the front, back and a selfie, when he asks, then he sees that all three are there.
- **AC-2:** Given anyone asks for these images through the user endpoints, also Ali himself, then there is no picture and no link.
- **AC-3:** Given Ali sends an image again, then the new one replaces it, and the old file is deleted for good.
- **AC-4 (AC-IDV-003):** Given he chooses a driving licence from Pakistan, then it is refused. From the UK it is accepted (AC-IDV-002).
- **AC-5:** Given a file breaks the rules for photos (M2-13, AC-3), then it is refused. Hidden data, such as the place, is removed.
- **AC-6:** Given Farhan manages Ali's draft, then he can send Ali's ID document. When he sends a selfie, he gets `403`, because only Ali can take it.
- **AC-7:** Given he changes the type or country of the document, then the old front and back are deleted, because they show another document.
- **AC-8:** Given R2 is not set up or doesn't answer, then he gets a "try again" error, and what was there stays.
- **AC-9:** Given 30 images were sent for one candidate in 24 hours, then the next one is refused.

## Affected modules

New folder `internal/verification`. `internal/storage`, `internal/config`, `.env.example`, `docs/R2_SETUP.md`, one migration, `openapi.yaml`. New optional variable `R2_ID_BUCKET`, a separate bucket. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /api/v1/identity` | none | `200` `{ "document": { "type", "country" }, "hasFront", "hasBack", "hasSelfie" }` |
| `PUT /api/v1/identity/document` | `{ "type", "country" }` | `204` |
| `PUT /api/v1/identity/images/{kind}` | The picture, `Content-Type: image/jpeg` | `204` |

- `type`: `passport`, `national_id`, `driving_licence`. `kind`: `front`, `back`, `selfie`. A passport has no `back`.
- `document` is `null` until it is chosen. It must be chosen before `front` and `back`.

## Data and transaction behaviour

- New table `identity_files`: candidate, document type and country, a file ID for each image, and times.
- Driving licences are accepted only from a fixed list of countries without a national ID card: AU, CA, DK, GB, IE, NZ, US. M16-03 reviews this for each new market.
- The new file is stored, then the row changes, then the old file is deleted. If that last step fails, it is logged.

## Authorization behaviour

The candidate, and their Full manager for the document but not the selfie. From M2-20 on, the permission is `edit_profile`.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-4 | `400` | Field `type`: "Please use a passport or national ID card." |
| AC-5 | `400` | Field `image`: "Please take the picture again." |
| No document chosen, or `back` of a passport | `409` | "Please choose your document first." |
| AC-6 | `403` | "Only the candidate can take the selfie." |
| AC-8 | `503` | "This is not available right now. Please try again." |
| AC-9 | `429` | "Too many pictures today. Please try again tomorrow." |

Everything else is as in M2-01.

## Observability behaviour

Log why storage failed, with the file ID only. Never log a document type, country or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-9 | HTTP with the local database and a fake R2 server | `internal/verification` |
| Real R2 | Owner, after the setup | By hand |

Decided while building:

- The selfie can be sent before a document is chosen.
- Choosing the same document again keeps its images. Another document keeps the selfie.
- If the document changes while an image is being stored, that image is refused with `409`, because it shows the old document.
- An unknown `kind` gives `404` "Not found.", now also in `openapi.yaml`.
- If R2 doesn't answer when an old file must be deleted, the change is saved and the file ID is in the log. Nothing tries again by itself.
- The fake R2 of the photo tests moved to `internal/testr2`, so both tests use it.
- One more test package made all tests together use too many Postgres connections. `internal/testdb` now closes one connection per test early.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-9 | The endpoints were empty: `200` with nothing in it | pass |
| The document changes during an upload | Written after the code, so it never failed | pass |
| Migration | Up, down and up again on a local database | pass |
| Real R2 | Owner, step 5 of `docs/R2_SETUP.md` | not yet run |
