# Progress: ejaab-api

Update this file at the end of every slice.

## Done

- **Starter (M0):** `GET /health` with a test, `openapi.yaml`, `settings` migration (run on `ejaab-dev`), GitHub tests. Docker files are written but not tested.
- **S1.1.3:** Error format, request log, crash handling, `GET /health/ready`, and sqlc with the first database connection.
- **S1.5.1:** Settings store. `settings.OpenMarkets` reads the open markets from the database (Pakistan only at first).
- **S1.2.1:** Sign-up and login with an emailed code, with limits. A real email is not tested yet (see Waiting).

## Next

Do these in order. For each slice, publish the endpoints in `openapi.yaml` before writing the code, so mobile and admin can start.

1. **S1.4.1** Admin two-step login. Unblocks `ejaab-admin`
2. Then the rest of M1, in the order in `docs/milestones/M1-foundation-and-access.md`

## Waiting

- Run `goose up` on `ejaab-dev` to add the open markets setting from S1.5.1 and the login tables from S1.2.1 (owner)
- Resend account and key (`docs/RESEND_SETUP.md`), then add `JWT_SECRET`, `RESEND_API_KEY` and `EMAIL_FROM` to `.env` and log in once with a real email. The server does not start without these settings (owner)
- M8: if hosting puts another server in front of the API, change how the internet address is read, or all users share one login limit
- Before real users: Resend keeps its email logs, with email addresses, in the US, but NFR-SEC-034 says EU hosting. Decide whether to accept this (owner, with the lawyer)
- Update DEC-165 in `ejaab-requirements` from Brevo to Resend (owner)
