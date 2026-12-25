# M17: Richer Engagement

| | |
|---|---|
| Phase | P4: Growth |
| Previous milestone here | M16 |
| Read | In `docs/requirements/`: `PRIVACY_AND_VISIBILITY` §8; `CHAT_AND_MODERATION` |

**Goal (all projects together):** connected users can send voice notes and make video calls, and a user can see who viewed them.

## Slices in build order

**1. Who viewed my profile**
- S17.1.1 Opt-in setting that works both ways: you see viewers only if your own views are visible. _(also in `ejaab-mobile`, `ejaab-web`)_ [F17.1: DEC-090]
- S17.1.2 List of viewers, for Premium (DEC-115). _(also in `ejaab-mobile`, `ejaab-web`)_ [F17.1: DEC-090]

**2. Voice and video**
- S17.2.1 Voice notes in chat. _(also in `ejaab-mobile`, `ejaab-web`)_ [F17.2: DEC-077]
- S17.2.2 One-to-one video calls. _(also in `ejaab-mobile`, `ejaab-web`)_ [F17.2: DEC-077]
- S17.2.3 Wali can join a video call. _(also in `ejaab-mobile`, `ejaab-web`)_ [F17.2: DEC-077]

## Main rules

- A user sees who viewed them only if their own views are visible to others.
- Voice and video work only between accepted connections.
- The other person is told when a wali joins.

## Acceptance criteria

Written in the specs; the requirements have none yet.

## Open points

- **Reporting and moderating** voice notes and calls is not decided.
