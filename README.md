# ejaab-api

The Go API for Ejaab. The mobile, web and admin apps all use it.

## Run it

First set up `.env` (step 1 under Database): the server reads it and stops if a required setting is missing.

```bash
go run .                                  # start the server (Ctrl+C to stop)
curl http://localhost:8080/health         # in another terminal; prints: ok
curl http://localhost:8080/health/ready   # also checks the database
go test ./...                             # run every test
```

To read and try the endpoints in the browser, put `API_DOCS=true` in `.env`, restart the server and open http://localhost:8080/api/docs. "Try it out" sends real requests: they change the database in your `.env` and send real emails.

The tests need a local Postgres and `TEST_DATABASE_URL` (see `.env.example`). They refuse to use any other computer's database.

## Database

1. Copy `.env.example` to `.env` and paste in your Neon connection string.
2. Install goose once: `go install github.com/pressly/goose/v3/cmd/goose@latest`
3. Then:

```bash
goose status                        # which migrations have run
goose up                            # run the new ones
goose create add_something sql      # make a new migration file
```

Never edit a migration that has already run. Create a new one instead.

Queries are written as SQL in each feature folder, and sqlc turns them into Go functions in `internal/db`. After changing any SQL:

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0   # once
sqlc generate
```

## Docker (runs the image model)

Install it first: `docs/DOCKER_SETUP.md`.

```bash
docker compose up -d --build        # build and start the API and the image model
docker compose up -d image-model    # only the model, next to `go run .`
docker compose logs -f              # watch the logs
docker compose down                 # stop
```

## Files

| File                         | What it does                                                                        |
| ---------------------------- | ----------------------------------------------------------------------------------- |
| `main.go`                    | Starts the server and connects URLs to functions                                    |
| `main_test.go`               | Tests for `main.go`                                                                 |
| `internal/config/`           | Reads the settings from environment variables                                       |
| `internal/httpx/`            | The error format, request log and crash handling for every endpoint                 |
| `internal/health/`           | `GET /health/ready`                                                                 |
| `internal/auth/`             | Sign-up and login with an emailed code, Google or Apple, refresh, logout, and the access token check |
| `internal/accounts/`         | Reads the user's own account and saves its type, details, country and analytics answer |
| `internal/activity/`         | Records what users and website visitors do, with their approximate location         |
| `internal/admin/`            | Admin login with an emailed code and an authenticator app, logout, admin roles, admin users and option lists |
| `internal/apidocs/`          | The Swagger page at `/api/docs`, only when `API_DOCS=true`                          |
| `internal/notify/`           | Sends emails through Resend                                                         |
| `internal/chat/`             | The chat between two connected people, and the live connection that delivers messages |
| `internal/options/`          | The lists that users choose from, such as professions                               |
| `internal/profiles/`         | Reads the profile of a candidate and saves it, one section at a time                |
| `internal/settings/`         | Platform settings read from the database, e.g. the open markets                     |
| `internal/storage/`          | Keeps photos in Cloudflare R2 and makes links that open them for 15 minutes         |
| `internal/imagemodel/`       | Asks our own image model whether a picture is explicit                              |
| `image-model/`               | The container of that model, the only part in Python                                |
| `internal/testdb/`           | Gives each test its own temporary local database, never Neon                        |
| `internal/db/`               | Written by sqlc; don't edit by hand                                                 |
| `sqlc.yaml`                  | Settings for sqlc                                                                   |
| `openapi.yaml`               | The API contract; update it before writing an endpoint                              |
| `docs/RESEND_SETUP.md`       | How to set up Resend, which sends the login emails                                  |
| `docs/GOOGLE_SETUP.md`       | How to set up Google sign-in                                                        |
| `docs/APPLE_SETUP.md`        | How to set up Apple sign-in                                                         |
| `docs/LOCATION_SETUP.md`     | How to install the location file                                                    |
| `docs/R2_SETUP.md`           | How to set up Cloudflare R2, which stores the photos                                |
| `docs/WHATSAPP_SETUP.md`     | How to set up WhatsApp, which verifies phone numbers                                |
| `docs/DOMAIN_SETUP.md`       | How to set up `ejaab.app` and its email addresses                                   |
| `docs/DOCKER_SETUP.md`       | How to install Docker                                                               |
| `migrations/`                | Numbered SQL files that build the database                                          |
| `.github/workflows/test.yml` | Runs the tests on GitHub on every push                                              |
