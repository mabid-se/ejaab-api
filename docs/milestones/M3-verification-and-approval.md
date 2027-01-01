# M3: Verification and Approval

|                    |                                                                                                                               |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                                                                      |
| Previous milestone | M2                                                                                                                            |
| Also needed by     | `ejaab-mobile`, `ejaab-admin`                                                                                                 |
| Read               | In `docs/requirements/`: `IDENTITY_VERIFICATION`, `ADMIN_DASHBOARD`; `PROFILE_REQUIREMENTS` §4 and §4a; `TECHNICAL_DESIGN` §6 |

**Goal:** a profile goes from submission to discoverable through both admin queues.

## Slices in build order

**1. Identity**

- M3-01 ✅ Submit for verification: Submit for verification, using the ID and selfie capture built in M2-18. _(also in `ejaab-mobile`)_ [F3.1: DEC-096, DEC-097]
- M3-02 ✅ Verification queue: Verification Officer queue in admin: compare, approve, reject with reason; save a fingerprint of the ID number for bans (DEC-080). _(also in `ejaab-admin`)_ [F3.1: DEC-096, DEC-097]
- M3-03 ✅ Verification status: Verification status shown to the user; resubmission flow. _(also in `ejaab-mobile`)_ [F3.1: DEC-096, DEC-097]

**2. Profile approval**

- M3-04 ✅ Profile approval queue: photo-face check, free-text rules, policy checks. _(also in `ejaab-admin`)_ [F3.2: DEC-011, DEC-073, DEC-120]
- M3-05 ✅ Approve or reject profile: Approve / reject with reason; profile becomes discoverable only when both verification and approval pass. _(also in `ejaab-admin`)_ [F3.2: DEC-011, DEC-073, DEC-120]

**3. Limits**

- M3-08 ✅ Representative ID verification: Representative ID verification before invitations, chat or seeing full profiles (DEC-179). _(also in `ejaab-mobile`, `ejaab-admin`)_ [F3.3: DEC-049]
- M3-12 ✅ Unverified user limits: Block invitations, messages and images for unverified users. _(also in `ejaab-mobile`)_ [F3.5: DEC-012, DEC-054]

**4. Re-verification**

- M3-10 ✅ Pending profile changes: Pending-change handling; old verified data stays live. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F3.4: DEC-098, DEC-123]
- M3-09 ✅ Re-verification warning: Warning before saving name, gender, DOB or main-photo changes (DEC-194). **Built in the same session as M3-10.** _(also in `ejaab-mobile`)_ [F3.4: DEC-098, DEC-123]
- M3-11 ✅ Document expiry: Reminder before the ID document expires, and a new check when it does (DEC-196). _(also in `ejaab-mobile`)_ [F3.4: DEC-098, DEC-123]

**5. Admin overview**

- M3-13 ✅ Admin home page: Admin home page with queue counts; reports and appeals are added in M7. _(also in `ejaab-admin`)_ [F3.6: DEC-103]
- M3-14 ✅ User lookup: User and representative lookup. _(also in `ejaab-admin`)_ [F3.6: DEC-103]

**6. Image model and edit checks**

- M3-06 ✅ Image model container: Image-model container and API call, moved from M6 (DEC-155, DEC-163). **Needs Docker.** [F3.2: DEC-011, DEC-073, DEC-120]
- M3-07 Automatic edit checks: Automatic checks on photo and free-text edits after approval; suspicious edits wait for a moderator (DEC-177). _(also in `ejaab-mobile`, `ejaab-admin`)_ [F3.2: DEC-011, DEC-073, DEC-120] **Needs M3-06.**

## Main rules

- Discoverable only when the account is `active`, verification `verified`, approval `approved` and visibility `discoverable` (DEC-011).
- A representative's verification never replaces the candidate's.
- Driving licences are accepted only from countries without a national ID card.
- Only Super Admin, Admin and Verification Officer can view ID documents. Moderators see the selfie, but never the ID (DEC-195). Every view is logged.
- A moderator reviews a profile only after the identity is verified (DEC-195).
- Clean edits go live at once. Suspicious ones wait for a moderator while the old version stays live.

## Acceptance criteria

AC-ADM-001; AC-IDV-001, 004 and 005 (002 and 003 are done in M2-18); AC-PRF-010, 014, 015; AC-ROL-006; the ID-document part of AC-PRV-005.

## Open points

None. M3-12 builds one reusable check, and M5 and M6 use it (owner, 2026-12-29).
