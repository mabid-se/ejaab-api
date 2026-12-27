# M7: Safety, Moderation and Data Lifecycle

|                    |                                                                                                 |
| ------------------ | ----------------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                                        |
| Previous milestone | M6                                                                                              |
| Also needed by     | `ejaab-mobile`, `ejaab-admin`                                                                   |
| Read               | In `docs/requirements/`: `CHAT_AND_MODERATION` §7, `SECURITY_AND_COMPLIANCE`, `ADMIN_DASHBOARD` |

**Goal:** a report can go from submission to enforcement and appeal, and deletion, restore and retention work as specified.

## Slices in build order

**1. Moderation**

- M7-01 Report users and messages: Report user and report message, with categories and evidence. _(also in `ejaab-mobile`)_ [F7.1]
- M7-02 Moderation queue: Moderation queue; staff access to reported chats only, logged (DEC-060). _(also in `ejaab-admin`)_ [F7.2: DEC-079]
- M7-03 Enforcement ladder: warning, restriction, suspension, ban. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F7.2: DEC-079]
- M7-04 Appeals review: Appeals reviewed by a different moderator. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F7.2: DEC-079]
- M7-05 Sensitive sect reports: Senior Moderators only, no automatic action (DEC-071). _(also in `ejaab-admin`)_ [F7.2: DEC-079]
- M7-06 User activity view: View one user's activity on an open case, logged (DEC-126). _(also in `ejaab-admin`)_ [F7.2: DEC-079]

**2. Account lifecycle**

- M7-09 Soft delete: Soft delete everywhere. [F7.4: DEC-076, DEC-080, DEC-124]
- M7-07 Deactivate and reactivate. _(also in `ejaab-mobile`)_ [F7.3: DEC-061, DEC-080, DEC-082]
- M7-08 Delete and restore account: Delete with subscription warning; restore within 1 year. _(also in `ejaab-mobile`)_ [F7.3: DEC-061, DEC-080, DEC-082]

**3. Retention**

- M7-10 Retention jobs: 1 year (profile, photos, ID images, and drafts that were cancelled or refused, M2-17), 1–2 years (safety records); legal hold. [F7.4: DEC-076, DEC-080, DEC-124]
- M7-12 Safety record archive: Restricted safety-record archive, opened with a ticket by Senior Moderator or above; no Support access (DEC-178). _(also in `ejaab-admin`)_ [F7.4: DEC-076, DEC-080, DEC-124]
- M7-11 Admin hard delete: Admin hard delete with reason and second approval for chats/reports. _(also in `ejaab-admin`)_ [F7.4: DEC-076, DEC-080, DEC-124]

**4. Security**

- M7-15 Device alerts and sessions: New-device alerts; active sessions with remote logout. _(also in `ejaab-mobile`)_ [F7.6: DEC-107]
- M7-14 iOS screenshot detection: iOS recording block, screenshot detection, warning, logging and owner notification. _(also in `ejaab-mobile`)_ [F7.5: DEC-083, DEC-131]

## Main rules

- Staff read a chat only because of a report, with the right role, and every view is logged.
- Suspensions and bans need Senior Moderator or above. An appeal goes to a different moderator.
- Sect reports go to Senior Moderators only, trigger nothing automatically, and the accused is never told the accusation.
- Profile, photos and ID images are deleted 1 year after account deletion (owner, 2026-12-27; it was 3 months). Safety records last 1 to 2 years. A legal hold stops deletion.
- Hard delete is Super Admin only, with a reason, plus a second approval for chats and reports.
- Support can never open the safety archive, even with a ticket.

## Acceptance criteria

AC-SEC-001 to 006; AC-ADM-002, 003; AC-CHT-005; AC-PRV-005.

## Owner needs to provide

- Legal answer on retention periods (OQ-007) before M7-10
