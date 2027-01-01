# ejaab-api

The Go API for Ejaab, a privacy-first Muslim matrimonial platform launching in Pakistan. The mobile, web and admin apps all use it, and **every business rule lives here**.

**The owner is new to Go and Docker.** Use the simplest approach, comment each Go idea the first time it appears, and explain non-obvious backend choices in one or two plain sentences.

## Hard rules

- **Never read, print, search or edit a real `.env` file.** Use only `.env.example`, and tell the owner what to add. The owner runs commands that load secrets.
- **Commit and push only slice branches of an approved milestone run** (see Workflow), or when the owner asks. Never push to `main`, force-push, merge or open a pull request.
- Use Conventional Commits. **No Claude signature, `Co-Authored-By` line or session link** in commits, branches or pull request text.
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

The owner approves a whole milestone at once. One session drafts all its specs, then **each slice is built in its own new session**. A new session knows only what is in the repository, so write every decision into the specs.

1. **Specs:** take the current milestone from `docs/PROGRESS.md`. On a branch such as `M1-Specs`, draft the specs of all its remaining slices (`write-spec`). Ask all questions together, each with a recommendation. Then stop until the owner approves. Write the answers into the specs, set them to `Status: approved`, and put the build order in `docs/PROGRESS.md`.
2. **Contract:** add the approved endpoints to `openapi.yaml`, commit and push that branch, and tell the owner it is ready. This ends the specs session.
3. **Build, one slice per session:** take the first unfinished slice in `docs/PROGRESS.md`. Check that its spec is approved, that there are no uncommitted changes, and that the current branch is the previous slice's (or the specs branch, for the first). If not, stop and tell the owner. Start a branch from it, named like `M1-18-SettingsScreen`. Build it test-first (`tdd`) and check it (`finish-slice`). Put ✅ after its ID in the milestone file (`- M1-04 ✅ Translation files`) and update `docs/PROGRESS.md`.
4. **Push** the branch only when every check passes. Then stop: the next slice starts in a new session.
5. **If blocked** or the spec is wrong, don't guess: push nothing, write the reason under "Waiting" in `docs/PROGRESS.md`, and tell the owner.
6. **After the last slice,** give the owner one pull request title and description for the last branch, which holds the whole milestone, and a short list of what they must do.

- **Notes:** each slice has `docs/specs/<slice-id>-<slug>-notes.md` next to its spec. While drafting or building, write every question to the owner there, with its options, the recommendation, the owner's answer and the date. Add what you decided without asking. If an answer changes the behaviour, update the spec too. Example: `M3-06-image-model-container-notes.md`.
- Mockup slices are never part of a run: the owner does them separately in the app projects, one at a time.
- When the owner must set something up (keys, accounts), write a guide in `docs/` as short, simple steps, not paragraphs.

## You own the API contract

The other apps are built from `openapi.yaml`, each slice after the same slice has ✅ here, so:
- Add a slice's endpoints to `openapi.yaml` **first**, right after the specs are approved, and tell the owner the contract is ready.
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
| `docs/prompts/README.md` | The owner's prompts: A writes a milestone's specs, B builds the next slice, C fixes errors and findings, D drafts a mockup |
| `docs/STANDARDS.md` | Full engineering rules |
| `docs/requirements/` | What the product must do. Read only the files a slice needs |
| `docs/requirements/OPEN_QUESTIONS_AND_DECISIONS.md` | The meaning of every DEC-xxx. Search it for the number; don't read it all |

`docs/STANDARDS.md`, `docs/requirements/`, `docs/prompts/`, the spec template and `.claude/skills/` are **generated copies: do not edit them**. The masters are in the owner's `ejaab-requirements` folder; propose changes to the owner. Some documents mention files that exist only there.
