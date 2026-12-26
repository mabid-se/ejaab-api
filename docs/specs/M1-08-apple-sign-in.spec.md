# M1-08: Apple sign-in

Status: implemented

## Goal

A person can sign up or log in with their Apple account (DEC-106). It works like Google sign-in (M1-07) and reuses its code. Apple requires it on iOS when Google is offered.

## Non-goals

- The button in the app (`ejaab-mobile`), and Apple sign-in on the web (M9).
- Reading the person's name from Apple.
- Telling Apple when an account is deleted. M7-09 builds account deletion and must include this. It will need a secret Apple key; this slice does not.

## Acceptance criteria

- **AC-1:** Given Hafsa is new, when she signs in with Apple and shares her email, then her account is created and she gets an access token and a refresh token.
- **AC-2:** Given Hafsa chooses "Hide My Email", when she signs in, then her account is created with the private address that Apple gives her.
- **AC-3:** Given Ali signed up with an emailed code, when he signs in with Apple and shares the same email, then he gets into the same account.
- **AC-4:** Given Ali has used Apple before, when Apple sends no email or a different one, then he still gets into the same account.
- **AC-5:** Given a proof is expired, changed, signed by someone else, or made for another app, when it is sent, then it is refused and no account is created.
- **AC-6:** Given a first sign-in has no email, or Apple has not verified it, when it is sent, then the person is told to use an emailed code.
- **AC-7:** Given an account is already connected to one Apple account, when a different one arrives with the same email, then it is refused as in AC-6.
- **AC-8:** Given Apple's public keys can't be fetched, or Apple sign-in is not set up on this server, when Ali tries, then he gets a "try again" error.

## Affected modules

- `internal/auth`: a handler that shares the check from M1-07, SQL and tests.
- One new migration, `internal/db` regenerated, `internal/config`, `main.go`, `openapi.yaml`, `.env.example`.
- New setup guide for the owner: `docs/APPLE_SETUP.md`, in short steps.

New optional setting: `APPLE_CLIENT_IDS`, our app's ID at Apple (`app.ejaab`, DEC-164). It is not secret. No new dependency.

## API contract

`POST /api/v1/auth/apple`, public.

Request: `{ "idToken" }`, which Apple calls the "identity token". Success: `200` `{ "accessToken", "refreshToken" }`.

## Data and transaction behaviour

- New column `accounts.apple_id`: Apple's fixed ID for the person, unique, empty if unused. The account is found by this ID first, then by email.
- Everything else is as in M1-07.
- **Known limit:** someone who signed up by email and later chooses "Hide My Email" gets a second account, because Apple does not tell us their real address.

## Authorization behaviour

Anyone may call it. The account comes only from the checked proof.

## Error behaviour

| Case                   | Status | Message                                                                         |
| ---------------------- | ------ | ------------------------------------------------------------------------------- |
| No proof sent, or AC-5 | `400`  | Field `idToken`: "Apple sign-in did not work. Please try again."                |
| AC-6, AC-7             | `409`  | "Please log in with a code sent to your email instead."                         |
| AC-8                   | `503`  | "Apple sign-in is not available right now. Please try again or use your email." |
| Database down          | `500`  | "Something went wrong. Please try again."                                       |

## Observability behaviour

Log why the keys could not be fetched. Never log a proof, email or Apple ID.

## Test evidence

Tests use a fake key server and proofs signed with a test key. Nothing calls Apple.

| Criterion    | Test                                             | Where                         |
| ------------ | ------------------------------------------------ | ----------------------------- |
| AC-1 to AC-8 | HTTP with the local database and fake key server | `internal/auth/apple_test.go` |
| Real login   | Owner, after the Apple setup, on an iPhone       | By hand                       |

Results on 2026-12-27. Each test was seen failing first, then passing, except where noted:

| Criterion               | Failed with                                                                | Now         |
| ----------------------- | -------------------------------------------------------------------------- | ----------- |
| AC-1, AC-2              | `501`                                                                      | pass        |
| AC-1, "verified" as text | `400`: Apple may send `"true"` instead of `true`                          | pass        |
| AC-3                    | Passed at once. Failed when the "email exists" rule was removed on purpose | pass        |
| AC-4                    | Four accounts instead of one                                               | pass        |
| AC-5                    | Passed at once (shared with Google). Failed when the checks of the signature, times, app and sender were removed on purpose | pass |
| AC-6, AC-7              | `200`                                                                      | pass        |
| AC-8, not set up        | Passed at once. Failed when the check was removed on purpose               | pass        |
| AC-8, keys not fetched  | Passed at once (shared with Google)                                        | pass        |
| Two sign-ups at once    | Passed at once. Failed when the "email exists" rule was removed on purpose | pass        |
| Database down, log      | Passed at once                                                             | pass        |
| Address and setting     | `404`, and an empty list                                                   | pass        |
| Apple's real keys       | Fetched and read once by hand                                              | pass        |
| Real login              | Owner, after the Apple setup, on an iPhone                                 | not yet run |

Apple does not allow its keys to be kept (`no-store`), so they are fetched at every Apple login.
