# M1-19: Event recording

Status: implemented

## Goal

Record everything that logged-in users and guests do, with device and approximate location, in our own database (DEC-119, DEC-126). Usage events need consent (DEC-181). Safety events are always recorded.

## Non-goals

- Reading events: the dashboards are M15-03, and one user's activity is a later admin slice.
- Deleting events after 24 months (M15-05), and an outside analytics tool.
- Connecting the website and asking its visitors for consent: M9-06. Until then the API is ready, but no guest events arrive.
- Tracking people in the mobile app before they log in (DEC-128).

## Acceptance criteria

- **AC-1:** Given Hafsa agreed to analytics, when the app sends that she opened it, viewed a screen or did an action, then it is saved with her account, time, device, country and city.
- **AC-2:** Given Hafsa views the same screen 5 times between 10:00 and 11:00, then there is one entry with the count 5. At 11:00 a new entry starts.
- **AC-3:** Given Hafsa refused or has not answered, when the app sends usage events, then none is saved. The app gets the same answer as in AC-1.
- **AC-4:** Given a visitor agreed on the website, when it sends events with their guest ID, then they are saved as in AC-1 and AC-2, without an account.
- **AC-5:** Given any consent answer, when Hafsa signs up or logs in, by any method, then a safety event is saved. Safety events are never joined together.
- **AC-6:** Given an event is saved, then only a shortened internet address is stored: `203.0.113.77` becomes `203.0.113.0`.
- **AC-7:** Given the location can't be found, or the location file is not installed, when an event is saved, then country and city are empty, and nothing fails.
- **AC-8:** Given an event name is unknown or belongs to a safety event, a detail is badly written, or there are no events or more than 50, when they are sent, then all are refused and the wrong field is named.
- **AC-9:** Given one user has 2,000 usage entries in the last 24 hours, or guests at one shortened address have 10,000, when more arrive, then new entries are dropped, so nobody can fill the database.
- **AC-10:** Given the access token is wrong or expired, or there is neither a token nor a guest ID, when events are sent, then the result is `401`.

## Affected modules

- New folder `internal/activity`: the recording function, location lookup, handler, SQL and tests.
- `internal/auth`: records the safety events. One new migration, `internal/db` regenerated, `internal/config`, `main.go`, `openapi.yaml`, `.env.example`.
- New setup guide for the owner: `docs/LOCATION_SETUP.md`, in short steps.

New optional setting: `LOCATION_FILE`, the path of the free **DB-IP City Lite** file. The file stays out of Git. Its licence requires a link to DB-IP.com on pages that show the data.

New dependency: **`github.com/oschwald/maxminddb-golang/v2`**, which reads this file format. Writing our own reader is not worth it.

## API contract

`POST /api/v1/events`, with `Authorization: Bearer <access token>` for a user, or a `guestId` in the body for a visitor. With a token, `guestId` is ignored.

Request: `{ "guestId", "events": [{ "name": "screen_viewed", "detail": "home" }] }`, with 1 to 50 events. Success: `204`, no body.

| Event           | Kind   | Sent by        | `detail`                            |
| --------------- | ------ | -------------- | ----------------------------------- |
| `app_opened`    | Usage  | App or website | none                                |
| `screen_viewed` | Usage  | App or website | The screen, such as `home`          |
| `action_done`   | Usage  | App or website | The action, such as `choose-country` |
| `signed_up`     | Safety | Server         | none                                |
| `logged_in`     | Safety | Server         | none                                |

`detail` is 1 to 50 small letters, digits or `-`. It never holds a name, ID or typed text. Because screens and actions are free names, new features need no API change.

`guestId` is a random UUID that the website creates **only after** the visitor agrees, and deletes if they change their mind. The device comes from the `User-Agent` header, so mobile should send a useful one, such as `Ejaab/1.0.0 (Android 15; Pixel 8)`.

## Data and transaction behaviour

- New table `activity_events`: ID, account or guest ID, name, kind, detail, count, device (at most 200 characters), country, city, shortened address, time.
- One usage entry per person, event and detail in each clock hour (UTC). It keeps the first time, device and location of that hour. An hour keeps the table small, and the count means no visit is lost.
- The time is the server's, so events should be sent within about a minute.
- The full address is used only in memory and never sent to an outside service.
- A safety event is saved in the same transaction as the login.
- A guest's events are not connected to their account when they sign up later.

## Authorization behaviour

A user can only add events to their own account, taken from the token. A guest ID gives access to nothing. No endpoint returns events.

## Error behaviour

| Case          | Status | Message                                   |
| ------------- | ------ | ----------------------------------------- |
| AC-8, or a badly written `guestId` | `400` | Names the field in `errors` |
| AC-10         | `401`  | "Please log in again."                    |
| Database down | `500`  | "Something went wrong. Please try again." |

## Observability behaviour

At start, log once if the location file is missing or can't be read. Never log an event, address, guest ID or location.

**For M8:** if hosting puts another server in front of the API, the address must be read differently, or every location is wrong.

## Test evidence

| Criterion     | Test                                                       | Where                                |
| ------------- | ---------------------------------------------------------- | ------------------------------------ |
| AC-1 to AC-10 | HTTP with the local database and a tiny test location file | `internal/activity/activity_test.go` |
| AC-5          | HTTP login by email, Google and Apple                      | `internal/auth`                      |
| Real use      | Owner logs in and sees the row on `ejaab-dev`              | By hand                              |

Results (2026-12-27). "On purpose" means the rule was broken in a temporary copy to prove that the test notices:

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 | Nothing was saved | pass |
| AC-2 | Passed with the AC-1 code. Failed when the hour was changed to a day on purpose | pass |
| AC-3 | Failed when the consent check was removed on purpose | pass |
| AC-4 | `500` | pass |
| AC-5 | No events, for all three login methods | pass |
| AC-6 | Passed with the AC-1 code. Failed when the full address was kept on purpose | pass |
| AC-7 | Passed with the AC-1 code. Crashed when the check for a missing file was removed on purpose | pass |
| AC-8 | `204` | pass |
| AC-9 | Failed when the limit, and then the lock, was removed on purpose | pass |
| AC-10 | `500` without a guest ID, `204` for a deleted account | pass |
| Endpoint is connected | `404` when the line in `main.go` was removed on purpose | pass |
| Real location file | By hand: an address in Pakistan gave PK and Islamabad, one in the UK gave GB and London | pass |
| Migration and server | By hand on a local database: up, down, up, then real requests | pass |
| Real use | Owner, on `ejaab-dev` | not yet run |

Decided while building:

- A first login saves only `signed_up`, not `logged_in` as well.
- A wrong event is named by its place, counted from 0, such as `events[2].detail`.
- A deleted account gets `401`, like every other endpoint.
- The country is saved as its two-letter code, such as `PK`.
