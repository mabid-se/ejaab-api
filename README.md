# ejaab-api

The Go API for Ejaab. The mobile, web and admin apps all use it.

## Run it

```bash
go run .                            # start the server (Ctrl+C to stop)
curl http://localhost:8080/health   # in another terminal; prints: ok
go test ./...                       # run every test
```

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

## Docker (needed only near launch)

```bash
docker compose up -d                # build and start
docker compose logs -f              # watch the logs
docker compose down                 # stop
```

## Files

| File | What it does |
|---|---|
| `main.go` | Starts the server and connects URLs to functions |
| `main_test.go` | Tests for `main.go` |
| `openapi.yaml` | The API contract; update it before writing an endpoint |
| `migrations/` | Numbered SQL files that build the database |
| `.github/workflows/test.yml` | Runs the tests on GitHub on every push |
