# M2-19: Candidate consent link

Status: implemented

## Goal

The candidate gets a one-time link from their representative, sees who made the profile, and agrees or refuses. By agreeing, the profile becomes theirs (DEC-048, DEC-108, DEC-176).

## Non-goals

- Matching the selfie to the ID, and refusing to submit a profile without consent: M3 (AC-ROL-006).
- The download page (`ejaab-web`), and the reminder after 14 days (M2-22).
- A link that is sent by us through WhatsApp: Farhan shares it himself.

## Acceptance criteria

- **AC-1:** Given Farhan has a draft for Ali, when he asks for a link, then he gets one to share. If he gives Ali's email, we also email it.
- **AC-2:** Given Ali opens the link, then he sees his first name, Farhan's name and "Father", before he logs in. Nothing else from the profile is shown.
- **AC-3:** Given Ali logs in with his own account and agrees, then the profile is his. He can read and change it, and set his own privacy.
- **AC-4:** Given he agreed, then we keep a record of who agreed, to whom, with which relationship, to which text, and when.
- **AC-5:** Given he agreed but has no selfie, then the status is `selfie_needed`. After the selfie (M2-18) it is `complete`.
- **AC-6:** Given Ali refuses, also without logging in, then the draft is hidden and later deleted, as in M2-17 AC-7, and Farhan's account shows no candidate.
- **AC-7:** Given the link was used, is older than 14 days, or was replaced by a newer one, then it no longer works.
- **AC-8:** Given Farhan opens the link himself, or someone who already has a profile does, when they agree, then it is refused and the link still works for Ali.
- **AC-9:** Given Farhan asks for a sixth link in 24 hours, then it is refused.
- **AC-10:** Given the email can't be sent, then he gets an error and can try again.

## Affected modules

`internal/accounts`, `internal/notify` (a new email), one migration, `openapi.yaml`. No new dependency.

## API contract

| Method and path | Request | Success |
| --- | --- | --- |
| `POST /api/v1/representative/consent-link` | `{ "email" }`, optional | `201` `{ "url", "expiresAt" }` |
| `POST /api/v1/links/view` (public) | `{ "token" }` | `200` `{ "kind": "consent", "candidateFirstName", "representativeName", "relationship" }` |
| `POST /api/v1/links/accept` (logged in) | `{ "token", "agreed": true }` | `204` |
| `POST /api/v1/links/decline` (public) | `{ "token" }` | `204` |

- The address is `https://ejaab.app/link/<token>`. Its first part is a constant in `internal/config/constants.go` (M2-25). The app opens it, or `ejaab-web` shows the download page. M2-21 uses the same address, so the web needs only one page.
- `consentStatus` is `not_needed` (the candidate made the profile), `waiting`, `selfie_needed` or `complete`. It is in `GET /api/v1/profile`, and for Farhan in `GET /api/v1/account`.

## Data and transaction behaviour

- New table `links`: kind, candidate, scrambled token, created, expiry and used time. New table `consents` (AC-4), which is never changed.
- Agreeing connects the account, saves the consent and uses up the link in one transaction. An account without a type becomes a candidate, and an empty sign-up country is filled from the profile.
- The email address is used once and not saved.
- Order in the app: log in, agree, take the selfie. DEC-048 names the same three steps in another order. This order means that no picture is stored for someone who has not agreed.

## Authorization behaviour

Only the draft's representative makes links. Viewing and refusing need only the link, so nobody must make an account to say no. The token is long and random, so it can't be guessed. Only the logged-in person who agrees gets the profile.

## Error behaviour

| Case | Status | Message |
| --- | --- | --- |
| AC-7 | `410` | "This link no longer works. Please ask for a new one." |
| AC-8 | `409` | "Please log in with the candidate's own account." |
| `agreed` is not true | `400` | Field `agreed`: "Please agree first." |
| No draft, or Ali already joined | `409` | "There is no draft that needs consent." |
| AC-9 | `429` | "Too many links today. Please try again tomorrow." |
| AC-10 | `503` | "We could not send the email. Please try again." |

## Observability behaviour

Log why an email failed. Never log a link, token, name or email.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-10 | HTTP with the local database and a fake email service | `internal/accounts` |
| Real use | Owner, with two phones or accounts, from `ejaab-mobile` | By hand |

Decided while building:

- The spec had no text for the consent (AC-4). It is now: "I agree to this profile, and I agree that Farhan Ahmed manages it for me." It is in `openapi.yaml`, the app shows it, and the record keeps it with the name. The owner can change it in `internal/accounts/consent.go` and `openapi.yaml` together.
- The limit of 5 links counts for the representative, so cancelling a draft and starting again gives no extra links.
- If the email can't be sent, the new link is deleted, the old one still works, and the try doesn't count for the limit.
- AC-8 also refuses every account that chose "representative", even without a name.
- An account that is not a representative gets `409` "Only a representative can do this." when it asks for a link, as in M2-17.
- M2-21 adds its kind to the `CHECK` on `links.kind`.

Results (2026-12-27):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-10 | The endpoints were empty: `200` with nothing in it | pass |
| `consentStatus` in the profile (AC-5) | `null` | pass |
| Two people agree and one refuses at the same moment | The endpoints were empty | pass |
| Text of the email | Written after the code, so it never failed | pass |
| Migration | Up, down and up again on a local database | pass |
| Real use | Owner, from `ejaab-mobile` | not yet run |
