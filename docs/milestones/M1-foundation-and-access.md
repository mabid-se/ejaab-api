# M1: Foundation and Access

|                    |                                                                                           |
| ------------------ | ----------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                                  |
| Previous milestone | M0 (starter, done)                                                                        |
| Also needed by     | `ejaab-mobile`, `ejaab-admin`                                                             |
| Read               | In `docs/requirements/`: `TECHNICAL_DESIGN`, `SECURITY_AND_COMPLIANCE`, `ADMIN_DASHBOARD` |

**Goal:** a user can sign up and log in by all three methods, an admin can log in with two-step login, and settings and audit logs work.

## Slices in build order

**1. Base**

- M1-03 ✅ API skeleton: API skeleton with health check, error format, logging. [F1.1]
- M1-05 ✅ Swagger page: Swagger page for the API at `/api/docs`, off on live servers. [F1.1]
- M1-17 ✅ Settings store: Admin-configurable settings store (limits, periods, thresholds). [F1.5]

**2. Unblock the other apps**

- M1-06 ✅ Email code login: Email code sign-up and login, with rate limiting (NFR-036). _(also in `ejaab-mobile`)_ [F1.2: DEC-106] **Unblocks mobile.**
- M1-13 ✅ Admin two-step login: Admin login with mandatory two-step login and rate limiting (NFR-036). _(also in `ejaab-admin`)_ [F1.4: DEC-103, DEC-105] **Unblocks admin.**

**3. Accounts**

- M1-09 ✅ Sessions and logout: Session handling and logout. _(also in `ejaab-mobile`)_ [F1.2: DEC-106]
- M1-10 ✅ Account types: candidate account, representative account. _(also in `ejaab-mobile`)_ [F1.3: DEC-002]
- M1-11 ✅ Gender and age: Gender and date-of-birth capture with 18+ block (DEC-068). _(also in `ejaab-mobile`)_ [F1.3: DEC-002]
- M1-12 ✅ Country check: Country-of-residence check against the open-markets setting; Pakistan only at launch (DEC-174). Needs M1-17. _(also in `ejaab-mobile`)_ [F1.3: DEC-002]

**4. Admin control**

- M1-14 ✅ Admin roles: Role-based access: six admin roles and their permissions. _(also in `ejaab-admin`)_ [F1.4: DEC-103, DEC-105]
- M1-16 ✅ Admin users: Super Admin adds, removes and changes roles. _(also in `ejaab-admin`)_ [F1.4: DEC-103, DEC-105]
- M1-15 ✅ Audit log: Audit log for all admin actions. _(also in `ejaab-admin`)_ [F1.4: DEC-103, DEC-105]
- M1-18 ✅ Settings screen: Settings screen in admin, with audit logging of changes. _(also in `ejaab-admin`)_ [F1.5] **Needs M1-14 and M1-15.**

**5. Remaining**

- M1-07 ✅ Google sign-in. _(also in `ejaab-mobile`)_ [F1.2: DEC-106]
- M1-08 ✅ Apple sign-in. _(also in `ejaab-mobile`)_ [F1.2: DEC-106]
- M1-19 ✅ Event recording: Event recording service with approximate location from IP. [F1.6: DEC-119, DEC-126]
- M1-20 ✅ Analytics consent: Analytics consent prompt for all users (DEC-181); safety/fraud events always on. _(also in `ejaab-mobile`)_ [F1.6: DEC-119, DEC-126]

## Main rules

- Access token about 15 minutes; refresh token stored in `sessions`. Logout deletes it (`TECHNICAL_DESIGN` §7).
- No account under 18 (DEC-068). Only residents of open countries can register; nationality is not restricted (DEC-174).
- An admin without two-step login set up cannot get in, and no admin can log in as a user (DEC-105).
- Every admin action is audit-logged.
- Analytics needs consent from every user; safety and fraud events do not (DEC-181). Location comes from the IP only, never GPS.

## Acceptance criteria

AC-ADM-005, AC-PRF-016, plus the 18+ rule (FR-PRF-005).

## Owner needs to provide

- Resend account and key: M1-06
- Google and Apple developer setup: M1-07, M1-08

## Open points

- **Soft delete** is planned in M7-09, but the first `accounts` table is created here. Suggestion: follow the rule from this table on.
