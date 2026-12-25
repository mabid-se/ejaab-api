# M13: Web Launch

| | |
|---|---|
| Phase | P2: User web app |
| Previous milestone here | M12 |
| Read | In `docs/requirements/`: `PRIVACY_AND_VISIBILITY` §2 |

**Goal (all projects together):** the full web app is live with the same features as mobile.

## Slices in build order

**1. Photos on the web**
- S13.2.1 Candidate's choice: clear photos on the web, or mobile app only. _(also in `ejaab-mobile`, `ejaab-web`)_ [F13.2: DEC-183]
- S13.2.2 Viewer watermark, and blur when the window loses focus. _(also in `ejaab-web`)_ [F13.2: DEC-183]

## Main rules

- Until the candidate chooses, photos stay blurred on the web (FR-PRV-014).
- The API decides whether the web receives a clear photo; the page never hides one itself.

## Acceptance criteria

Written in the specs, from the requirement files above.
