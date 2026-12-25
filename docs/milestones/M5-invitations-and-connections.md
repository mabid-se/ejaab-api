# M5: Invitations and Connections

| | |
|---|---|
| Phase | P1: Mobile MVP, marketing site and admin |
| Previous milestone | M4 |
| Also needed by | `ejaab-mobile` |
| Read | In `docs/requirements/`: `INVITATION_AND_CONNECTIONS`; `MATCHMAKING_REQUIREMENTS` §4 and §6; `PRIVACY_AND_VISIBILITY` |

**Goal:** the Ali / Hafsa / Laiba / Shanza scenario passes (AC-INV-001 to 003).

## Slices in build order

**1. Send**
- S5.1.1 Send invitation with eligibility check against "Who can send me invitations" (DEC-053). _(also in `ejaab-mobile`)_ [F5.1]
- S5.1.2 Daily limits shared across representatives (DEC-055); everyone gets the Premium limit, about 30, in the free year (DEC-117). _(also in `ejaab-mobile`)_ [F5.1]
- S5.1.3 Optional note with moderation and contact-detail blocking (DEC-058). _(also in `ejaab-mobile`)_ [F5.1]

**2. Respond**
- S5.6.1 Invitation and relationship event history, including acting representative. _(also in `ejaab-mobile`)_ [F5.6: DEC-017] **Built early so every later action is recorded.**
- S5.2.1 Accept (candidate only), reject, withdraw (DEC-046, DEC-057). _(also in `ejaab-mobile`)_ [F5.2]
- S5.2.2 Rejection effects and generic "no longer available" message (DEC-015). _(also in `ejaab-mobile`)_ [F5.2]

**3. Afterwards**
- S5.4.1 End connection; block; hide from a specific user. _(also in `ejaab-mobile`)_ [F5.4: DEC-016, DEC-057]
- S5.4.2 Hide my profile from everyone, and show it again (DEC-061). _(also in `ejaab-mobile`)_ [F5.4: DEC-016, DEC-057]
- S5.5.1 Closing status; close pending invitations; optional success consent. _(also in `ejaab-mobile`)_ [F5.5: DEC-059]
- S5.7.1 Private: accepted connections only. Open: verified users who pass the invitation filter (DEC-175). _(also in `ejaab-mobile`)_ [F5.7: DEC-175, DEC-085]

**4. Timed**
- S5.3.1 Reminder jobs at 7 and 30 days. [F5.3: DEC-056, DEC-066]
- S5.3.2 Expiry at 90 days; one re-invite; second expiry hides profile. [F5.3: DEC-056, DEC-066]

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
