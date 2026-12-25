# M4: Discovery and Matching

| | |
|---|---|
| Phase | P1: Mobile MVP, marketing site and admin |
| Previous milestone | M3 |
| Also needed by | `ejaab-mobile` |
| Read | In `docs/requirements/`: `MATCHMAKING_REQUIREMENTS`, `AI_REQUIREMENTS`, `PRIVACY_AND_VISIBILITY` |

**Goal:** verified users get explained daily recommendations and can search without seeing anyone they shouldn't.

## Slices in build order

**1. Search**
- S4.1.1 Search with the searcher's filters; opposite gender only. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- S4.1.2 Exclusion rules: blocks, hides, rejections, ended connections, Not interested, Found my match, hidden profiles. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- S4.1.3 Blurred cards for unverified users (DEC-054). _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- S4.1.4 Field visibility enforcement on profile view. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]

**2. Matching engine**
- S4.2.2 Compatibility rules from the approved tables (DEC-184). [F4.2: DEC-008, DEC-039, DEC-121]
- S4.2.1 Mutual Mandatory check. [F4.2: DEC-008, DEC-039, DEC-121] **Built after S4.2.2, because Mandatory fails only on a Conflict.**
- S4.2.3 Internal score and admin-configurable minimum (40% at launch). [F4.2: DEC-008, DEC-039, DEC-121]
- S4.2.4 Rough effect shown when setting a preference to Mandatory (DEC-185). _(also in `ejaab-mobile`)_ [F4.2: DEC-008, DEC-039, DEC-121]

**3. Explanations**
- S4.3.1 Sentence templates and explanation builder. [F4.3: DEC-009, DEC-102]
- S4.3.2 Privacy check: no hidden fields or Mandatory preferences revealed (FR-AI-032). [F4.3: DEC-009, DEC-102]

**4. Recommendations**
- S4.4.1 Daily job producing 5–10 recommendations per user. [F4.4: DEC-100]
- S4.4.2 Recommendations screen with explanations; "Not interested", which can be undone in settings (DEC-059). _(also in `ejaab-mobile`)_ [F4.4: DEC-100]
- S4.4.3 Close matches section (DEC-185). _(also in `ejaab-mobile`)_ [F4.4: DEC-100]

**5. Shortlist**
- S4.5.1 Candidates, Full managers and Assistants can shortlist profiles. _(also in `ejaab-mobile`)_ [F4.5: DEC-046]

## Main rules

- Search uses only the searcher's filters. Recommendations need both people to pass each other's Mandatory preferences.
- Score = share of the viewer's Preferred items that match; "Worth discussing" counts half. Minimum 40% (a setting). Never shown to users.
- Explanations never reveal a hidden field, a score or the other person's Mandatory preferences.
- Close matches miss exactly one of the viewer's own Mandatory preferences. The other person's are always respected.
- Matching rules are plain functions without database access, tested from the tables in `MATCHMAKING_REQUIREMENTS` §8.
- Nothing is inferred, and no data goes to an outside AI service.

## Acceptance criteria

AC-PRF-001, 006, 007, 008, 013; AC-MAT-003, 009, 010, 011; AC-AI-001 to 004; AC-ROL-011; AC-PRV-003.
AC-MAT-001 and 007 are finished in M5, when invitations exist.

## Open points

- **S4.1.2** needs the `relationship_events` table before M5 fills it. Suggestion: create the table here and test with fake rows.
