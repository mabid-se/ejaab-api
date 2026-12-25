# M2: Profiles and Representatives

| | |
|---|---|
| Phase | P1: Mobile MVP, marketing site and admin |
| Previous milestone | M1 |
| Also needed by | `ejaab-mobile`, `ejaab-admin` (S2.5.1), `ejaab-web` (S2.6.3) |
| Read | In `docs/requirements/`: `PROFILE_REQUIREMENTS`, `PRIVACY_AND_VISIBILITY`, `USER_ROLES_AND_PERMISSIONS`; `MATCHMAKING_REQUIREMENTS` §1 and §4 |

**Goal:** a candidate, or a representative with the candidate's consent, can complete a full profile with preferences, photos and privacy settings.

## Slices in build order

**1. Option lists**
- S2.5.1 Admin screens to manage option lists. _(also in `ejaab-admin`)_ [F2.5: DEC-122] **S2.1.2 depends on it.**

**2. Profile fields**
- S2.1.1 Basic fields: name, nationality (multiple), origin, residence country/city. _(also in `ejaab-mobile`)_ [F2.1: DEC-091 to DEC-095]
- S2.1.2 Education and profession two-level lists (DEC-092). _(also in `ejaab-mobile`)_ [F2.1: DEC-091 to DEC-095]
- S2.1.3 Languages with level; height (cm, ft/in display). _(also in `ejaab-mobile`)_ [F2.1: DEC-091 to DEC-095]
- S2.1.4 Three free-text sections with contact-detail blocking (DEC-095). _(also in `ejaab-mobile`)_ [F2.1: DEC-091 to DEC-095]

**3. Lifestyle, religion and expectations**
- S2.2.1 Religious practice fields (DEC-033), sect, movement, madhhab (DEC-034, DEC-037). _(also in `ejaab-mobile`)_ [F2.2]
- S2.2.2 Marital status and children fields (DEC-043, DEC-025). _(also in `ejaab-mobile`)_ [F2.2]
- S2.2.3 Family involvement, living arrangement, relocation (DEC-031, DEC-021, DEC-022). _(also in `ejaab-mobile`)_ [F2.2]
- S2.2.4 Career fields, marriage timeline, revert, smoking (DEC-026, DEC-069, DEC-027, DEC-041). _(also in `ejaab-mobile`)_ [F2.2]

**4. Partner preferences**
- S2.3.1 Mandatory / Preferred / No Preference per field, with field-level restrictions (FR-MAT-003). _(also in `ejaab-mobile`)_ [F2.3: DEC-006]
- S2.3.4 Preferred by default, and a limit on Mandatory preferences (DEC-185). _(also in `ejaab-mobile`)_ [F2.3: DEC-006]
- S2.3.2 "Prefer not to say" warning (DEC-070). _(also in `ejaab-mobile`)_ [F2.3: DEC-006]
- S2.3.3 "Who can send me invitations" setting (DEC-053). _(also in `ejaab-mobile`)_ [F2.3: DEC-006]

**5. Photos, privacy and phone**
- S2.4.1 Photo upload; at least one required (DEC-091). _(also in `ejaab-mobile`)_ [F2.4]
- S2.4.2 Album and photo privacy; photo never more open than album (DEC-013); "Blur until I accept" (DEC-086). _(also in `ejaab-mobile`)_ [F2.4]
- S2.4.3 Field visibility levels (DEC-088), first-name-only option (DEC-089), phone number Private or Open (DEC-175). _(also in `ejaab-mobile`)_ [F2.4]
- S2.7.1 "Verify with WhatsApp" flow; "Not verified" label otherwise. _(also in `ejaab-mobile`)_ [F2.7: DEC-108]

**6. Representatives**
- S2.6.1 Representative creates a draft profile for a candidate. _(also in `ejaab-mobile`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.2 ID document upload and live selfie capture in the app (used here and in M3; DEC-096, DEC-097). _(also in `ejaab-mobile`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.3 Candidate consent link by email or share sheet, opening the app or a store-download page; consent screen with live selfie (DEC-048, DEC-108, DEC-176). An officer matches the selfie to the ID in M3. _(also in `ejaab-mobile`, `ejaab-web`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.4 Roles: Full manager, Assistant, Wali; candidate customises permissions. _(also in `ejaab-mobile`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.7 Basic push notifications: register the device and send generic text (DEC-152). _(also in `ejaab-mobile`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.5 Max 3 representatives; add/remove; candidate one-tap re-confirm; notifications of changes; activity history (DEC-047, DEC-050). _(also in `ejaab-mobile`)_ [F2.6: DEC-046 to DEC-050]
- S2.6.8 Scheduled-job runner that retries and alerts an admin after repeated failure (DEC-154, NFR-012). [F2.6: DEC-046 to DEC-050]
- S2.6.6 14-day consent reminder (DEC-048). [F2.6: DEC-046 to DEC-050]

## Main rules

- Marriage timeline, family involvement, movement and madhhab can never be Mandatory. At most 5 Mandatory preferences (a setting).
- Never collect: complexion, caste, alcohol, immigration status, or children's names, ages or photos. *Married* and *Separated* are not offered.
- A photo is never more visible than its album. Only age is shown, never the date of birth.
- The candidate chooses phone visibility; there is no default (DEC-175).
- Only the candidate can grant the Wali role, remove a representative or delete the profile. No role can accept an invitation.
- Without consent, a drafted profile cannot be submitted for verification.

## Acceptance criteria

AC-PRF-002 to 005, 009, 011, 012; AC-MAT-008; AC-PRV-002; AC-ROL-003 to 007, 009.
AC-ROL-006 is finished in M3, when submitting exists. AC-ROL-010 is post-MVP (DEC-131).

## Owner needs to provide

- Cloudflare R2 bucket and keys: S2.4.1
- WhatsApp Business number: S2.7.1

## Open points

- **Consent for religious data** (OQ-012) awaits legal review. It may add a consent step to S2.2.1.
