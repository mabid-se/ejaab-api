# M7: Safety, Moderation and Data Lifecycle

| | |
|---|---|
| Phase | D. Safe and live |
| Previous milestone | M6 |
| Also needed by | `ejaab-mobile`, `ejaab-admin` |
| Read | In `docs/requirements/`: `CHAT_AND_MODERATION` §7, `SECURITY_AND_COMPLIANCE`, `ADMIN_DASHBOARD` |

**Goal:** a report can go from submission to enforcement and appeal, and deletion, restore and retention work as specified.

## Slices in build order

**1. Moderation**
- S7.1.1 Report user and report message, with categories and evidence. _(also in `ejaab-mobile`)_ [F7.1]
- S7.2.1 Moderation queue; staff access to reported chats only, logged (DEC-060). _(also in `ejaab-admin`)_ [F7.2: DEC-079]
- S7.2.2 Enforcement ladder: warning, restriction, suspension, ban. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F7.2: DEC-079]
- S7.2.3 Appeals reviewed by a different moderator. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F7.2: DEC-079]
- S7.2.4 Sensitive sect reports: Senior Moderators only, no automatic action (DEC-071). _(also in `ejaab-admin`)_ [F7.2: DEC-079]

**2. Account lifecycle**
- S7.4.1 Soft delete everywhere. [F7.4: DEC-076, DEC-080, DEC-124]
- S7.3.1 Deactivate and reactivate. _(also in `ejaab-mobile`)_ [F7.3: DEC-061, DEC-080, DEC-082]
- S7.3.2 Delete with subscription warning; restore within 3 months. _(also in `ejaab-mobile`)_ [F7.3: DEC-061, DEC-080, DEC-082]

**3. Retention**
- S7.4.2 Retention jobs: 3 months (profile, photos, ID images), 1–2 years (safety records); legal hold. [F7.4: DEC-076, DEC-080, DEC-124]
- S7.4.4 Restricted safety-record archive, opened with a ticket by Senior Moderator or above; no Support access (DEC-178). _(also in `ejaab-admin`)_ [F7.4: DEC-076, DEC-080, DEC-124]
- S7.4.3 Admin hard delete with reason and second approval for chats/reports. _(also in `ejaab-admin`)_ [F7.4: DEC-076, DEC-080, DEC-124]

**4. Security**
- S7.6.1 New-device alerts; active sessions with remote logout. _(also in `ejaab-mobile`)_ [F7.6: DEC-107]
- S7.5.2 iOS recording block, screenshot detection, warning, logging and owner notification. _(also in `ejaab-mobile`)_ [F7.5: DEC-083, DEC-131]

## Main rules

- Staff read a chat only because of a report, with the right role, and every view is logged.
- Suspensions and bans need Senior Moderator or above. An appeal goes to a different moderator.
- Sect reports go to Senior Moderators only, trigger nothing automatically, and the accused is never told the accusation.
- Profile, photos and ID images are deleted 3 months after account deletion. Safety records last 1 to 2 years. A legal hold stops deletion.
- Hard delete is Super Admin only, with a reason, plus a second approval for chats and reports.
- Support can never open the safety archive, even with a ticket.

## Acceptance criteria

AC-SEC-001 to 006; AC-ADM-002, 003; AC-CHT-005; AC-PRV-005.

## Owner needs to provide

- Legal answer on retention periods (OQ-007) before S7.4.2

## Open points

- **Admin user lookup** (`ADMIN_DASHBOARD` §3.6, AC-ADM-001) has no slice.
- **Activity log clean-up after 24 months** (DEC-126) has no slice. It isn't needed until 24 months after launch.
