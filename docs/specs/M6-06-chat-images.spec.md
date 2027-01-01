# M6-06: Chat images

Status: implemented

## Goal

Connected people send images, and each one is checked before it arrives (DEC-018, DEC-153).

## Non-goals

- Text under an image, several images at once, video, or editing an image.
- Warning or banning the sender: M7-03. Deleting old files: M7-10.

## Acceptance criteria

- **AC-1:** Given Ali sends a normal photo, then Hafsa gets it within 30 seconds, as a message with an image (NFR-005).
- **AC-2 (AC-CHT-008):** Given the model gives 0.9 or more, then it is rejected. Hafsa never gets it, and nothing tells her.
- **AC-3:** Given the model gives 0.2 to 0.9, or doesn't answer, then it waits for a moderator. Ali sees "being checked", and Hafsa sees nothing.
- **AC-4:** Given Omar approves it, then it arrives as a new message at that moment. If he rejects it, Ali sees that it was not delivered.
- **AC-5:** Given the chat ended or is paused while it waited, then an approved image is not delivered.
- **AC-6:** Given Omar opens a waiting image, then he sees only the image, not the chat, its texts or the names. Every view and decision is in the audit log.
- **AC-7:** Given the phone saved the place inside the photo, then the stored file no longer has it.
- **AC-8:** Given Ali sent 30 images in 24 hours, also rejected ones, then the next one is refused.
- **AC-9:** Given someone who can't read the chat, then they never get a link. A link works for 15 minutes.
- **AC-10:** Given the same image is sent twice because the network failed, then it is saved once.

## Affected modules

`internal/chat`, `internal/admin`, `internal/config`, `.env.example`, `docs/R2_SETUP.md`, one migration, `openapi.yaml`. Uses `internal/imagemodel` (M3-06) and the photo cleaning of M2-13. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `PUT /api/v1/chats/{id}/images/{messageId}` | The image, `Content-Type: image/jpeg` | `201` the message |
| `GET /api/v1/admin/chat-images?page=1` | none | `200` `{ "data": [{ "id", "sentAt" }], "meta" }`, the oldest first |
| `GET /api/v1/admin/chat-images/{id}` | none | `200` `{ "id", "url", "sentAt" }` |
| `POST /api/v1/admin/chat-images/{id}/approve` and `/reject` | none | `204` |

- A message gets `image`: `{ "url", "status" }` or `null`. `status` is `delivered`, `in_review` or `rejected`. Its `text` is then `null`. A rejected image has no link.
- An image that was approved after the chat closed is `rejected` for the sender.
- The sender's side sees all three. The other side only ever gets `delivered`.
- The admin home page (M3-13) also counts the waiting images.

## Data and transaction behaviour

- New table `chat_images`: the message, status, times and who decided. The files are in their own private bucket, `R2_CHAT_BUCKET` (FR-CHT-022).
- The file is stored first, then the model is asked, then the message is saved. A slow model never blocks the chat.
- A rejected file stays in the bucket as evidence for M7, and nobody gets a link.
- An approved image gets its place and time in the chat when it is approved, so Hafsa doesn't miss it.

## Authorization behaviour

Sending: as in M6-04. The queue: `review_profiles`, so moderators and above, never Support.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| Not a JPEG, over 3 MB, or a side under 400 or over 4096 pixels | `400` | Field `image`: "Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high." |
| AC-8 | `429` | "Too many images today. Please try again tomorrow." |
| R2 is off | `503` | "Photos are not available right now. Please try again." |
| Omar decides on an image that was decided already | `409` | "This was already decided." |
| There is no such image | `404` | "Image not found." |

## Observability behaviour

Log why the storage or the model failed. Never log an image, link, score or person.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-5, AC-7 to AC-10 | HTTP and WebSockets, a fake R2 and a fake model | `internal/chat` |
| AC-4, AC-6 | HTTP | `internal/admin` |
| Real use | Owner, with the real container and bucket | By hand |

Results on 2027-01-02:

- **AC-1 to AC-5, AC-7 to AC-10:** the tests first failed (`501`, not built yet), then passed.
- **AC-6 and the home page:** the tests first failed (`404`, and no `chatImages`), then passed.
- **Real image model:** a drawn picture of 4096 x 4096 was checked and delivered in 1.1 seconds, with a fake R2.
- **Not tried:** the real R2, and pictures that the real model finds explicit or uncertain.

Decided by the owner on 2027-01-01: Under 0.2 is delivered, 0.9 or more is rejected, and the rest waits for a moderator, who sees only the image. At most 30 images a day.
