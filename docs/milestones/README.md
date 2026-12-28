# Phases and Milestones: ejaab-api

**Phase → milestone → slice.** This page shows the phases and milestones. Open a milestone file to see its slices.
Read only the milestone you are working on, plus the files it lists. Every slice starts with a spec that the owner approves (`docs/prompts/README.md`).

## P0: Technical design and setup

M0, setup. Done; see `docs/PROGRESS.md`.

## P1: Mobile MVP, marketing site and admin

Launch the mobile apps in Pakistan with full trust, privacy and safety.

| Milestone | Slices here | File |
|---|---|---|
| M1: Foundation and Access | 17 | [M1-foundation-and-access.md](M1-foundation-and-access.md) |
| M2: Profiles and Representatives | 25 | [M2-profiles-and-representatives.md](M2-profiles-and-representatives.md) |
| M3: Verification and Approval | 14 | [M3-verification-and-approval.md](M3-verification-and-approval.md) |
| M4: Discovery and Matching | 14 | [M4-discovery-and-matching.md](M4-discovery-and-matching.md) |
| M5: Invitations and Connections | 12 | [M5-invitations-and-connections.md](M5-invitations-and-connections.md) |
| M6: Chat | 11 | [M6-chat.md](M6-chat.md) |
| M7: Safety, Moderation and Data Lifecycle | 14 | [M7-safety-and-data-lifecycle.md](M7-safety-and-data-lifecycle.md) |
| M8: Launch Readiness | 4 | [M8-launch-readiness.md](M8-launch-readiness.md) |

## P2: User web app

The same features at ejaab.app, using the same API.

| Milestone | Slices here | File |
|---|---|---|
| M9: Web Foundation and Access | 2 | [M9-web-foundation-and-access.md](M9-web-foundation-and-access.md) |
| M10: Web Profiles, Representatives and Verification | 2 | [M10-web-profiles-and-verification.md](M10-web-profiles-and-verification.md) |
| M11: Web Discovery and Invitations | none | |
| M12: Web Chat | 3 | [M12-web-chat.md](M12-web-chat.md) |
| M13: Web Launch | 2 | [M13-web-launch.md](M13-web-launch.md) |

## P3: Before the free year ends

Paid plans are live before the 12 free months end, plus the features left out of the MVP.

| Milestone | Slices here | File |
|---|---|---|
| M14: Monetization | 13 | [M14-monetization.md](M14-monetization.md) |
| M15: Deferred Features | 3 | [M15-deferred-features.md](M15-deferred-features.md) |
| M16: New Market Readiness | 1 | [M16-new-market-readiness.md](M16-new-market-readiness.md) |

**Deadline:** M14 must be live before the free year ends (DEC-113).

## P4: Growth

Richer communication, more languages and markets.

| Milestone | Slices here | File |
|---|---|---|
| M17: Richer Engagement | 5 | [M17-richer-engagement.md](M17-richer-engagement.md) |
| M18: Reach | 4 | [M18-reach.md](M18-reach.md) |

## P5: Future

Ideas that need legal review or proof first.

| Milestone | Slices here | File |
|---|---|---|
| M19: Future Ideas | 5 | [M19-future-ideas.md](M19-future-ideas.md) |

Total here: 151 slices. Plans for P3 to P5 may change after launch.

## How these files fit with the others

- These files are this project's plan. They are written by hand.
- `DELIVERY_PLAN.md` in `ejaab-requirements` is the master for all four projects and shows every phase, milestone and slice in one place. When a slice changes there, update it here too. `sync-docs.mjs` warns when a slice is missing on either side, but not when only the wording changed.
- Milestone numbers and slice IDs are the same in all four projects.
- The text in square brackets after a slice is its feature number and that feature's decisions.
- ✅ after a slice ID means the slice is done in this project. Keep it after the ID: `sync-docs.mjs` needs the ID to come first.
- `docs/PROGRESS.md` records what is done and what is next.
- "Open points" are for the owner to decide. They are not approved work.

## Which repository goes first

The API leads, one slice at a time: approve the spec, publish the endpoints in `openapi.yaml`, tell the owner, then build. The apps start a slice when the same slice has ✅ here (owner, 2026-12-29).
