# Progress: ejaab-api

Update this file at the end of every slice.

## Done

- **Starter (M0):** `GET /health` with a test, `openapi.yaml`, `settings` migration (run on `ejaab-dev`), GitHub tests. Docker files are written but not tested.
- **S1.1.3:** Error format, request log, crash handling, `GET /health/ready`, and sqlc with the first database connection.
- **S1.5.1:** Settings store. `settings.OpenMarkets` reads the open markets from the database (Pakistan only at first).
- **S1.2.1:** Sign-up and login with an emailed code, with limits. Tested with a real email on `ejaab-dev` (2026-12-26).
- **S1.4.1:** Admin login with an emailed code, then an authenticator app. Tested with a real email and authenticator app on `ejaab-dev` (2026-12-26).

## Next

Do these in order. For each slice, publish the endpoints in `openapi.yaml` before writing the code, so mobile and admin can start.

1. The rest of M1, from **S1.2.4**, in the order in `docs/milestones/M1-foundation-and-access.md`

## Waiting

- M8: if hosting puts another server in front of the API, change how the internet address is read, or all users share one login limit
- Before real users: Resend keeps its email logs, with email addresses, in the US, but NFR-SEC-034 says EU hosting. Decide whether to accept this (owner, with the lawyer)
- Note in `TECHNICAL_DESIGN` §7 in `ejaab-requirements` that admins get one 12-hour token instead of two tokens (owner)
- Update DEC-165 in `ejaab-requirements` from Brevo to Resend (owner)
