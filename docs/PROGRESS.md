# Progress: ejaab-api

Update this file at the end of every slice.

## Done

- **Starter (M0):** `GET /health` with a test, `openapi.yaml`, `settings` migration (run on `ejaab-dev`), GitHub tests. Docker files are written but not tested.
- **M1-03:** Error format, request log, crash handling, `GET /health/ready`, and sqlc with the first database connection.
- **M1-17:** Settings store. `settings.OpenMarkets` reads the open markets from the database (Pakistan only at first).
- **M1-06:** Sign-up and login with an emailed code, with limits. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-13:** Admin login with an emailed code, then an authenticator app. Tested with a real email and authenticator app on `ejaab-dev` (2026-12-26).
- **M1-09:** Refresh, app logout, admin logout, and `auth.ForUser`, the check that protects endpoints for logged-in users. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-05:** Swagger page at `/api/docs`, only when `API_DOCS=true`. Tested in Chrome (2026-12-26).
- **M1-10:** Account types. A logged-in user chooses candidate or representative, and the app can read it. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-11:** Gender and date of birth for candidates, with the 18+ block. Tested by the owner on `ejaab-dev` (2026-12-26).
- **M1-12:** Country of residence. Only open countries are accepted (Pakistan only at first). Tested by the owner on `ejaab-dev` (2026-12-26).
- **M1-14:** Admin roles. Six roles with a fixed permission table, the check that protects admin endpoints, and `GET /api/v1/admin/me`. Not yet tried on `ejaab-dev`: run `goose up` first.
- **M1-16:** Admin users. A Super Admin lists, adds and removes admins and changes their roles. Not yet tried on `ejaab-dev`.
- **M1-15:** Audit log. Admin logins and changes to admins are recorded, and Super Admins and Admins can search the record. Not yet tried on `ejaab-dev`: run `goose up` first.

## Next

Do these in order. For each slice, publish the endpoints in `openapi.yaml` before writing the code, so mobile and admin can start.

The rest of M1, one new session per slice, in this order:

1. M1-18 Settings screen
2. M1-07 Google sign-in
3. M1-08 Apple sign-in
4. M1-20 Analytics consent (before M1-19, so nothing is recorded without a consent check)
5. M1-19 Event recording

## Waiting

- M8: if hosting puts another server in front of the API, change how the internet address is read, or all users share one login limit
- Before real users: Resend keeps its email logs, with email addresses, in the US, but NFR-SEC-034 says EU hosting. Decide whether to accept this (owner, with the lawyer)
