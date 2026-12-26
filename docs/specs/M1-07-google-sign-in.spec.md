# M1-07: Google sign-in

Status: implemented

## Goal

A person can sign up or log in with their Google account (DEC-106, DEC-145). The app gets a signed proof (an "ID token") from Google, and the API checks it and gives its own tokens.

## Non-goals

- Apple sign-in (M1-08), Google login for admins, and the button in the app (`ejaab-mobile`).
- Reading a name or photo from Google.
- Disconnecting Google from an account.

## Acceptance criteria

- **AC-1:** Given Hafsa is new and has a Gmail address, when she signs in with Google, then her account is created and she gets an access token and a refresh token.
- **AC-2:** Given Ali signed up with an emailed code, when he signs in with Google using the same Gmail address, then he gets into the same account. Both methods keep working.
- **AC-3:** Given Ali has used Google before, when his Google email later changes, then he still gets into the same account.
- **AC-4:** Given a proof is expired, changed, signed by someone else, or made for another app, when it is sent, then it is refused and no account is created.
- **AC-5:** Given Bilal's Google account uses an address that Google does not control, such as Yahoo, when he first signs in with Google, then he is told to use an emailed code.
- **AC-6:** Given an account is already connected to one Google account, when a different Google account arrives with the same email, then it is refused as in AC-5.
- **AC-7:** Given Google's public keys can't be fetched, when Ali signs in, then he gets a "try again" error.
- **AC-8:** Given Google sign-in is not set up on this server, when the app tries it, then it gets the same error as AC-7. Everything else works.
- **AC-9:** Given Hafsa signs in for the first time twice at the same moment, then only one account is created.

## Affected modules

- `internal/auth`: the handler, the check of the proof, SQL and tests. The end of the login is shared with the emailed code.
- One new migration, `internal/db` regenerated, `internal/config`, `main.go`, `openapi.yaml`, `.env.example`.
- New setup guide for the owner: `docs/GOOGLE_SETUP.md`, in short steps.

New optional setting: `GOOGLE_CLIENT_IDS`, our app's IDs at Google, separated by commas. They are not secret. No new dependency: `golang-jwt` is already used.

## API contract

`POST /api/v1/auth/google`, public.

Request: `{ "idToken" }`. Success: `200` `{ "accessToken", "refreshToken" }`, the same as the emailed code.

## Data and transaction behaviour

- New column `accounts.google_id`: Google's fixed number for the person, unique, empty if unused. The account is found by this number first, then by email.
- Google's public keys are kept in memory for as long as Google allows, then fetched again.
- The proof itself is never saved. Finding or creating the account and creating the session happen in one transaction.

## Authorization behaviour

Anyone may call it. The account comes only from the checked proof: its signature, sender, app ID and expiry time.

Google fully controls `@gmail.com` and company Google Workspace addresses. For any other address, the owner of the mailbox may have changed since Google checked it, so a stranger could get into someone's account. That is the reason for AC-5.

## Error behaviour

| Case          | Status | Message                                                                      |
| ------------- | ------ | ---------------------------------------------------------------------------- |
| No proof sent, or AC-4 | `400` | Field `idToken`: "Google sign-in did not work. Please try again."     |
| AC-5, AC-6    | `409`  | "Please log in with a code sent to your email instead."                      |
| AC-7, AC-8    | `503`  | "Google sign-in is not available right now. Please try again or use your email." |
| Database down | `500`  | "Something went wrong. Please try again."                                    |

No request limit is needed: unlike a 6-digit code, a signed proof can't be guessed, and no email is sent.

## Observability behaviour

Log why the keys could not be fetched. Never log a proof, email or Google number.

## Test evidence

Tests use a fake key server on this computer and proofs signed with a test key. Nothing calls Google.

| Criterion    | Test                                           | Where                          |
| ------------ | ---------------------------------------------- | ------------------------------ |
| AC-1 to AC-9 | HTTP with the local database and fake key server | `internal/auth/google_test.go` |
| Real login   | Owner, after the Google setup, from the app    | By hand                        |

Results on 2026-12-27. Each test was seen failing first, then passing, except where noted:

| Criterion           | Failed with                                                       | Now         |
| ------------------- | ----------------------------------------------------------------- | ----------- |
| AC-1                | `501`                                                             | pass        |
| AC-2                | Passed at once. Failed when the "email exists" rule was removed on purpose | pass |
| AC-3                | Three accounts instead of one                                     | pass        |
| AC-4                | `200` for another app, another sender, no expiry time and no person | pass      |
| AC-4, signature and expired | Passed at once. Failed when the check was removed on purpose | pass        |
| AC-5                | `200`, and an account was created                                 | pass        |
| AC-6                | `200`                                                             | pass        |
| AC-7, AC-8          | `200`                                                             | pass        |
| AC-9                | Passed at once. Failed when the "email exists" rule was removed on purpose | pass |
| Keys are kept       | 2 fetches instead of 1                                            | pass        |
| Database down       | Passed at once                                                    | pass        |
| Google's real keys  | Fetched and read once by hand                                     | pass        |
| Real login          | Owner, after the Google setup, from the app                       | not yet run |
