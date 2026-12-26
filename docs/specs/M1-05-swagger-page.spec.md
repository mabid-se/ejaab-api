# M1-05: Swagger page for the API

Status: implemented

## Goal

Let the owner read and try every endpoint in the browser at `http://localhost:8080/api/docs`. The page shows `openapi.yaml`, so it can't drift from the contract (DEC-144).

## Non-goals

- Showing the page on the live server. It stays off there.
- A login for the page, or our own design for it.
- Generating `openapi.yaml` from the code: the file is still written first, by hand.

## Acceptance criteria

- **AC-1:** Given the page is switched on, when the owner opens `/api/docs`, then Swagger shows every endpoint in `openapi.yaml`.
- **AC-2:** Given the page is switched on, when `/api/docs/openapi.yaml` is opened, then it is exactly the project's `openapi.yaml`.
- **AC-3:** Given the setting is missing or is anything except `true`, when either address is opened, then the answer is the normal `404`, as if the page did not exist.
- **AC-4:** Given the page is open, when the owner uses "Try it out" on `GET /health`, then the real answer is shown.
- **AC-5:** Given the owner pasted an admin token under "Authorize", when they try admin logout, then the token is sent with the request.

## Affected modules

- New folder `internal/apidocs`: the page, its handlers and tests.
- `internal/config` (one setting), `main.go`, `.env.example`, `README.md`.

New optional setting: **`API_DOCS`**. The owner adds `API_DOCS=true` to `.env` on their own computer, and never on a live server.

New dependency: **Swagger UI 5.36.0** (free, Apache 2.0). The browser loads it from the public file service jsDelivr, so nothing is added to the Go project. The version is fixed, and the browser refuses the file if its content ever changes. The page therefore needs internet.

## API contract

| Method and path              | Success                  |
| ---------------------------- | ------------------------ |
| `GET /api/docs`              | `200`, the HTML page     |
| `GET /api/docs/openapi.yaml` | `200`, the contract file |

These two are for people, not for the apps, so they are not added to `openapi.yaml`.

## Data and transaction behaviour

No database. `openapi.yaml` is built into the program, so it also works in Docker. After changing the file, restart the server to see the change.

## Authorization behaviour

Public while switched on. That is safe on the owner's computer; on a live server it would show strangers the full list of admin endpoints, which is why it is off by default.

"Try it out" sends real requests: with the owner's `.env` they change the `ejaab-dev` database and send real emails.

## Error behaviour

Switched off: `404` "Not found.", in the normal error format.

## Observability behaviour

Only the normal request log. Tokens typed into the page are not logged, and are forgotten when the page is reloaded.

## Test evidence

| Criterion                       | Test                       | Where                            |
| ------------------------------- | -------------------------- | -------------------------------- |
| AC-1 (page is sent), AC-2, AC-3 | HTTP                       | `main_test.go`                   |
| AC-3                            | Only `true` switches it on | `internal/config/config_test.go` |
| AC-1, AC-4, AC-5                | In a real browser          | By hand, owner                   |

Results on 2026-12-26:

| Criterion          | Failed with                                | Now                                                                                                                       |
| ------------------ | ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| AC-1, AC-2         | `404` for both addresses                   | pass. Chrome also showed all 10 endpoints                                                                                 |
| AC-3, switched off | Passed at once: the page did not exist yet | pass                                                                                                                      |
| AC-3, setting      | `true` did not switch it on                | pass                                                                                                                      |
| AC-4, AC-5         | Not applicable: checked after the build    | pass. Agent clicked through both in Chrome on 2026-12-26, with a temporary local database. The owner also opened the page |
