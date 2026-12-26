# M10: Web Profiles, Representatives and Verification

|                         |                                                                                   |
| ----------------------- | --------------------------------------------------------------------------------- |
| Phase                   | P2: User web app                                                                  |
| Previous milestone here | M9                                                                                |
| Read                    | In `docs/requirements/`: `IDENTITY_VERIFICATION`; `USER_ROLES_AND_PERMISSIONS` §4 |

**Goal (all projects together):** a user can complete, manage and verify a profile in the browser.

## Slices in build order

**1. Representatives on the web**

- M10-07 Web candidate consent: Candidate consent step in the browser (DEC-048). _(also in `ejaab-web`)_ [F10.2: DEC-046 to DEC-050]

**2. Verification on the web**

- M10-09 QR phone hand-off: Hand-off to the phone by QR code when the webcam check fails. _(also in `ejaab-mobile`, `ejaab-web`)_ [F10.3: DEC-096, DEC-183]

## Main rules

- The QR code is single-use, expires quickly and never contains personal data.
- Consent rules are the same as in the app.

## Acceptance criteria

Written in the specs, from the requirement files above.
