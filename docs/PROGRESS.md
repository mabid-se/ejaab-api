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
- **M1-18:** Settings screen (the API part). Super Admins and Admins see and change the open markets, and each change is in the audit log. Not yet tried on `ejaab-dev`.
- **M1-07:** Google sign-in. A person signs up or logs in with Google, and gets into the account they already have with the same email. Not yet tried with a real Google login.
- **M1-08:** Apple sign-in. It works like Google sign-in, also with "Hide My Email". Not yet tried with a real Apple login.
- **M1-20:** Analytics consent. A user allows or refuses the recording of how they use the app, and can change the answer at any time. Not yet tried on `ejaab-dev`: run `goose up` first.
- **M1-19:** Event recording. What users (who agreed) and website visitors do is saved with device and approximate location, and every sign-up and login is always saved. Not yet tried on `ejaab-dev`: run `goose up` first.

## Next

All slices of M1 are built. The owner does the steps below, then merges the pull request of `M1-19-EventRecording`, which holds the whole milestone.

After that: a specs session for M2, on the branch `M2-Specs`.

## Owner steps at the end of M1

The owner does these once, after the last slice (agreed 2026-12-27). At the end of each slice, add its steps here instead of giving them to the owner. Only tell the owner earlier if the next slice can't be built without a step. After the last slice, give the owner this whole list. The owner does the steps on the last slice's branch, and merges the pull request only when all of them are done.

1. Run `goose up` once, before starting the new version. It runs every new migration (M1-14, M1-15, M1-07, M1-08, M1-20 and M1-19).
2. M1-14: log in as an admin and open `GET /api/v1/admin/me`.
3. M1-16: add, change, remove and re-add an admin.
4. M1-15: open the audit log and check that the login and those changes are there.
5. M1-15: in the master `ADMIN_DASHBOARD.md` §2, add a row for `view_audit_log` (Super Admin and Admin).
6. M1-18: change the open markets from `PK` to `PK,GB` and back to `PK`, then check that both changes are in the audit log.
7. M1-07: follow `docs/GOOGLE_SETUP.md` to create the Google IDs and add `GOOGLE_CLIENT_IDS` to `.env`. Then log in with Google from the app (needs the button in `ejaab-mobile`).
8. M1-08: follow `docs/APPLE_SETUP.md` to turn on Apple sign-in, register our email sender at Apple and add `APPLE_CLIENT_IDS` to `.env`. Then log in with Apple on an iPhone (needs the button in `ejaab-mobile`).
9. M1-20: log in as a user and send `{"allowed": true}` to `PUT /api/v1/account/analytics-consent`, then `{"allowed": false}`. After each one, open `GET /api/v1/account` and check `analyticsConsent`.
10. M1-19: follow `docs/LOCATION_SETUP.md` to install the location file and add `LOCATION_FILE` to `.env`.
11. M1-19: log in, then look at the table `activity_events` in Neon. There is a new `logged_in` row. Its country and city are empty on your own computer, which is normal.

## Waiting

- M8: if hosting puts another server in front of the API, change how the internet address is read, or all users share one login limit and every event gets a wrong location. The live server also needs the location file (`docs/LOCATION_SETUP.md`), updated from time to time
- Before real users: Resend keeps its email logs, with email addresses, in the US, but NFR-SEC-034 says EU hosting. Decide whether to accept this (owner, with the lawyer)
