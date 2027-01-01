# M5: Invitations and Connections

|                    |                                                                                                                       |
| ------------------ | --------------------------------------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                                                              |
| Previous milestone | M4                                                                                                                    |
| Also needed by     | `ejaab-mobile`                                                                                                        |
| Read               | In `docs/requirements/`: `INVITATION_AND_CONNECTIONS`; `MATCHMAKING_REQUIREMENTS` §4 and §6; `PRIVACY_AND_VISIBILITY` |

**Goal:** the Ali / Hafsa / Laiba / Shanza scenario passes (AC-INV-001 to 003).

## Slices in build order

**1. Send**

- M5-01 ✅ Send invitation: Send invitation with eligibility check against "Who can send me invitations" (DEC-053). _(also in `ejaab-mobile`)_ [F5.1]
- M5-02 ✅ Daily invitation limits: Daily limits shared across representatives (DEC-055); everyone gets the Premium limit, about 30, in the free year (DEC-117). _(also in `ejaab-mobile`)_ [F5.1]
- M5-03 ✅ Invitation note: Optional note with moderation and contact-detail blocking (DEC-058). _(also in `ejaab-mobile`)_ [F5.1]

**2. Respond**

- M5-11 ✅ Invitation history: Invitation and relationship event history, including acting representative. _(also in `ejaab-mobile`)_ [F5.6: DEC-017] **Built early so every later action is recorded.**
- M5-04 ✅ Accept, reject, withdraw: Accept (candidate only), reject, withdraw (DEC-046, DEC-057). _(also in `ejaab-mobile`)_ [F5.2]
- M5-05 ✅ Rejection effects: Rejection effects and generic "no longer available" message (DEC-015). _(also in `ejaab-mobile`)_ [F5.2]

**3. Afterwards**

- M5-08 ✅ End, block, hide: End connection; block; hide from a specific user. _(also in `ejaab-mobile`)_ [F5.4: DEC-016, DEC-057]
- M5-09 ✅ Hide my profile: Hide my profile from everyone, and show it again (DEC-061). _(also in `ejaab-mobile`)_ [F5.4: DEC-016, DEC-057]
- M5-10 ✅ Found my match: Closing status; close pending invitations; optional success consent. _(also in `ejaab-mobile`)_ [F5.5: DEC-059]
- M5-12 ✅ Phone number visibility: Private: accepted connections only. Open: verified users who pass the invitation filter (DEC-175). _(also in `ejaab-mobile`)_ [F5.7: DEC-175, DEC-085]

**4. Timed**

- M5-06 ✅ Invitation reminders: Reminder jobs at 7 and 30 days. [F5.3: DEC-056, DEC-066]
- M5-07 ✅ Expiry and re-invite: Expiry at 90 days; one re-invite; second expiry hides profile. [F5.3: DEC-056, DEC-066]

## Main rules

- Only the candidate can accept. The other person learns about a wali before accepting.
- Rejection, hiding, ending, blocking and deletion all show the same message: "This profile is no longer available to you."
- A person who fails the invitation setting sees a generic message that never names the preference.
- Rejection works one way: the person who rejected may invite later. A block works both ways.
- Limits and periods come from settings.
- A phone number is never shown to unverified users, or because of a pending invitation.
- In the free year everyone gets the Premium limit, about 30 invitations a day, not 10 (DEC-117).

## Acceptance criteria

AC-INV-001 to 005, 007, 008; AC-MAT-001, 002, 004 to 007; AC-ADM-004; AC-PRV-001, 004, 006, 007; AC-ROL-001, 008.
AC-INV-006 and the chat parts are finished in M6.
