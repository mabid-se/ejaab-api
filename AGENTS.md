# ejaab-api

The Go API for Ejaab, a privacy-first Muslim matrimonial platform launching in Pakistan. The mobile, web and admin apps all use it, and **every business rule lives here**.

**The owner is new to Go and Docker.** Use the simplest approach, comment each Go idea the first time it appears, and explain non-obvious backend choices in one or two plain sentences.

## Hard rules

- **Never read, print, search or edit a real `.env` file.** Use only `.env.example`, and tell the owner what to add. The owner runs commands that load secrets.
- **Never commit or push** unless the owner explicitly asks. When a slice is done, give a ready-to-use Conventional Commits message.
- **Change files only in `ejaab-api`.** Other sessions may be working in the other repositories at the same time.
- Ask before adding a dependency.
- No personal data, tokens or message content in logs. Use fake data only.

## Mandatory skills

Load the matching skill **before** starting that work, every time. Skipping one is not allowed. If a skill disagrees with this file or the owner, they win over the skill.

| Skill | Load it before |
|---|---|
| `write-spec` | Starting a slice, or changing agreed behaviour |
| `tdd` | Writing or changing any behaviour |
| `new-endpoint` | Changing `openapi.yaml` or an HTTP handler |
| `new-migration` | Changing a table, column or index |
| `diagnosing-bugs` | Fixing anything broken, failing, flaky or slow |
| `finish-slice` | Saying anything is done |

## Workflow

1. Take the next slice from `docs/PROGRESS.md`; its milestone file in `docs/milestones/` has the full text, build order and main rules.
2. Write its spec (`write-spec`), then stop until the owner approves it.
3. Build it test-first (`tdd`).
4. Check it and hand it over (`finish-slice`). Then mark the slice done in its milestone file: put ✅ right after its ID (`- M1-04 ✅ Translation files`).

## You own the API contract

The other apps are built in parallel from `openapi.yaml`, so:
- Add a slice's endpoints to `openapi.yaml` **first**, right after its spec is approved, and tell the owner the contract is ready.
- Don't change or remove a published endpoint without telling the owner which apps are affected.

## Code rules

- Standard library first: `net/http`, no web framework. Later: sqlc with pgx for the database, goose for migrations.
- Each feature has a folder in `internal/` with its handlers, SQL and tests (`docs/requirements/TECHNICAL_DESIGN.md` §4).
- Handlers read the request, check permission, call one function and write the response.
- Take the user from the token, never from an ID sent by the client. Check permission on every non-public endpoint.
- Never edit a migration that has already run; create a new one. Test migrations on a temporary local database, never on Neon.

## Commands

| Command | Use |
|---|---|
| `go run .` | Start the server on port 8080 |
| `gofmt -l .` | List badly formatted files (should print nothing) |
| `go vet ./...` | Find common mistakes |
| `go test ./...` | Run every test |
| `goose -dir migrations -s create <name> sql` | New migration file |
| `goose up` | **Owner only**: loads `.env` and changes Neon |

## Where things are

| File | Use |
|---|---|
| `docs/PROGRESS.md` | What is done and what is next. Read this first |
| `docs/milestones/` | The plan: phases and milestones in `README.md`, slices in one file per milestone. Read only the current one |
| `docs/prompts/README.md` | The owner's prompts: A writes a spec, B builds it, C fixes errors and findings |
| `docs/STANDARDS.md` | Full engineering rules |
| `docs/requirements/` | What the product must do. Read only the files a slice needs |
| `docs/requirements/OPEN_QUESTIONS_AND_DECISIONS.md` | The meaning of every DEC-xxx. Search it for the number; don't read it all |

`docs/STANDARDS.md`, `docs/requirements/`, `docs/prompts/`, the spec template and `.claude/skills/` are **generated copies: do not edit them**. The masters are in the owner's `ejaab-requirements` folder; propose changes to the owner. Some documents mention files that exist only there.
