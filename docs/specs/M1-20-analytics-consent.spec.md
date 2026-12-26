# M1-20: Analytics consent

Status: implemented

## Goal

Every user is asked whether we may record how they use the app, and can change their answer at any time (DEC-181, NFR-082). This is the API part; the question is shown by `ejaab-mobile`.

Built **before** M1-19, so usage events are never recorded without a consent check.

## Non-goals

- Recording events: M1-19.
- Consent of website visitors who have no account (DEC-128), and the candidate's consent to a representative (DEC-048).
- The wording of the question and the privacy policy.

## Acceptance criteria

- **AC-1:** Given Hafsa was never asked, when the app reads her account, then her answer is `null`, so the app knows to ask.
- **AC-2:** Given Hafsa agrees or refuses, when the app reads her account, then it gets `true` or `false`, and does not ask again.
- **AC-3:** Given Hafsa agreed, when she later switches it off, then the new answer and its time replace the old ones.
- **AC-4:** Given Hafsa refuses, when she uses the app, then nothing else is blocked.
- **AC-5:** Given the answer is missing or is not true or false, when it is sent, then it is refused and her old answer stays.
- **AC-6:** Given nobody is logged in, or the account is deleted, when an answer is sent, then the result is `401`.

## Affected modules

- `internal/accounts`: one new handler, one new field in `GET /api/v1/account`, SQL and tests.
- One new migration, `internal/db` regenerated, `main.go`, `openapi.yaml`. No new dependency.

## API contract

Both need the header `Authorization: Bearer <access token>`.

| Method and path                         | Request               | Success                                              |
| --------------------------------------- | --------------------- | ---------------------------------------------------- |
| `PUT /api/v1/account/analytics-consent` | `{ "allowed": true }` | `204`, no body                                       |
| `GET /api/v1/account`                   | none                  | As today, plus `"analyticsConsent"`: `true`, `false` or `null` |

## Data and transaction behaviour

- Two new columns in `accounts`: the answer and the time it was given. Both are empty until the user answers. Only the latest answer is kept.
- Switching it off stops new recording. Events already recorded with consent stay until the normal 24-month limit (DEC-126).

## Authorization behaviour

A user can read and change only their own answer. The account comes from the token.

## Error behaviour

| Case          | Status | Message                                      |
| ------------- | ------ | -------------------------------------------- |
| AC-5          | `400`  | Field `allowed`: "Please choose yes or no." If it is not true or false, the general "The request could not be read." |
| AC-6          | `401`  | "Please log in again."                       |
| Database down | `500`  | "Something went wrong. Please try again."    |

## Observability behaviour

Log the cause of a `500`. Never log the answer with an account ID.

## Test evidence

| Criterion    | Test                         | Where                                |
| ------------ | ---------------------------- | ------------------------------------ |
| AC-1 to AC-6 | HTTP with the local database | `internal/accounts/accounts_test.go` |
| Real use     | Owner answers on `ejaab-dev` | By hand                              |

Results (2026-12-27):

| Criterion             | First run                                                                        | Now         |
| --------------------- | -------------------------------------------------------------------------------- | ----------- |
| AC-1                  | The field was missing from the answer                                            | pass        |
| AC-2                  | `404`                                                                            | pass        |
| AC-3                  | Passed at once. Failed when the old time was kept on purpose                     | pass        |
| AC-4                  | Passed at once: no other endpoint reads the answer                               | pass        |
| AC-5                  | `204`: a missing answer was saved as "no". Unreadable answers were already refused | pass      |
| AC-6                  | Passed at once. Failed when the "deleted" rule was removed on purpose            | pass        |
| Database down         | Passed at once                                                                   | pass        |
| Endpoint is connected | `404` when the line in `main.go` was removed on purpose                          | pass        |
| Migration             | By hand: up, down and up again on a local database that already had an account   | pass        |
| Real use              | Owner, on `ejaab-dev`                                                            | not yet run |
