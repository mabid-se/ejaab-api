# Milestones: ejaab-api

One file per milestone. Read only the one you are working on, plus the files it lists.
Every slice starts with a spec in `docs/specs/` that the owner approves.

| Phase | Milestone | File | Slices | Outcome |
|---|---|---|---|---|
| A. Foundation | M1 | `M1-foundation-and-access.md` | 15 | Users and admins can log in; settings and audit log work |
| B. Trusted profiles | M2 | `M2-profiles-and-representatives.md` | 23 | Full profiles, preferences, photos, representatives |
| B. Trusted profiles | M3 | `M3-verification-and-approval.md` | 12 | A profile goes from submitted to discoverable |
| C. Meeting and talking | M4 | `M4-discovery-and-matching.md` | 13 | Search and explained daily recommendations |
| C. Meeting and talking | M5 | `M5-invitations-and-connections.md` | 11 | Invite, accept, reject, end, block |
| C. Meeting and talking | M6 | `M6-chat.md` | 10 | Live chat with moderated images |
| D. Safe and live | M7 | `M7-safety-and-data-lifecycle.md` | 13 | Reports, enforcement, deletion, retention |
| D. Safe and live | M8 | `M8-launch-readiness.md` | 3 | Production is live and backups are tested |

Phases A to D are steps inside product phase P1 (the MVP). The starter (M0) is done.

## How these files fit with the others

- These files are this project's plan: which slices exist, their build order, the main rules and the acceptance criteria. They are written by hand.
- The owner's `DELIVERY_PLAN.md` in `ejaab-requirements` stays the master list for all four projects. When a slice changes there, update it here too. `sync-docs.mjs` warns when a slice is missing on either side, but not when only the wording changed.
- The text in square brackets after a slice is its feature number and that feature's decisions.
- `docs/PROGRESS.md` records what is done and what is next.
- Endpoints are not listed here. Each one is designed in its spec and published in `openapi.yaml`.
- "Open points" are gaps for the owner to decide. They are not approved work.

## Which repository goes first

The API leads, one slice at a time: approve the spec, publish the endpoints in `openapi.yaml`, tell the owner, then build. The apps can start as soon as the contract is published.
