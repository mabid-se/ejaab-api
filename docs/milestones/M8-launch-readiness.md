# M8: Launch Readiness

|                    |                                                                                        |
| ------------------ | -------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                               |
| Previous milestone | M7                                                                                     |
| Also needed by     | `ejaab-mobile`, `ejaab-web`, `ejaab-admin`                                             |
| Read               | In `docs/requirements/`: `NON_FUNCTIONAL_REQUIREMENTS`; `TECHNICAL_DESIGN` §10 and §11 |

**Goal:** the API runs in production, is monitored and backed up, and every acceptance criterion passes. The full launch checklist is in the owner's `MVP_SCOPE.md`.

## Slices in build order

- M8-14 Contact form: Contact page with form (sent by email via Resend). _(also in `ejaab-web`)_ [F8.5: DEC-168]
- M8-07 Production deployment: Production deployment, monitoring, nightly backups to R2 and a tested restore (DEC-186). [F8.4]
- M8-11 Success metrics: Count the four success metrics (DEC-130). [F8.4]
- M8-01 End-to-end tests: End-to-end test run against all acceptance criteria. _(also in `ejaab-mobile`, `ejaab-web`, `ejaab-admin`)_ [F8.1]

## Main rules

- Real users' data lives only in the `ejaab-prod` Neon project. `ejaab-dev` has fake data only (DEC-191).
- Backups are encrypted, kept 7 days in a private R2 bucket, and restored once before the first real user (DEC-186).
- Deployment is a short written checklist that uses Docker Compose.
- The owner runs anything that loads secrets or changes a real database.

## Acceptance criteria

Every AC in `docs/requirements/` that applies to the MVP, plus NFR-001 to 005, 010, 011 and 020.

## Owner needs to provide

- EU server, `ejaab-prod` Neon project and production keys
- Legal answers on OQ-007, OQ-012 and OQ-019

## Open points

- The Docker files are written but have never been tested. Suggestion: try them in M3, when M3-06 adds the image-model container.
