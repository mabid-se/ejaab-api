# M4: Discovery and Matching

|                    |                                                                                                  |
| ------------------ | ------------------------------------------------------------------------------------------------ |
| Phase              | P1: Mobile MVP, marketing site and admin                                                         |
| Previous milestone | M3                                                                                               |
| Also needed by     | `ejaab-mobile`                                                                                   |
| Read               | In `docs/requirements/`: `MATCHMAKING_REQUIREMENTS`, `AI_REQUIREMENTS`, `PRIVACY_AND_VISIBILITY` |

**Goal:** verified users get explained daily recommendations and can search without seeing anyone they shouldn't.

## Slices in build order

**1. Search**

- M4-01 ✅ Search with filters: Search with the searcher's filters; opposite gender only. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- M4-02 ✅ Search exclusion rules: Exclusion rules: blocks, hides, rejections, ended connections, Not interested, Found my match, hidden profiles. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- M4-03 ✅ Blurred cards: Blurred cards for unverified users (DEC-054). _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]
- M4-04 ✅ Profile view visibility: Field visibility enforcement on profile view. Also adds the level "Selected users", moved here from M2-14 and M2-15. _(also in `ejaab-mobile`)_ [F4.1: DEC-053, DEC-067]

**2. Matching engine**

- M4-06 ✅ Compatibility rules: Compatibility rules from the approved tables (DEC-184). [F4.2: DEC-008, DEC-039, DEC-121]
- M4-05 ✅ Mutual mandatory check. [F4.2: DEC-008, DEC-039, DEC-121] **Built after M4-06, because Mandatory fails only on a Conflict.**
- M4-07 ✅ Match score and minimum: Internal score and admin-configurable minimum (40% at launch). [F4.2: DEC-008, DEC-039, DEC-121]
- M4-08 ✅ Mandatory effect preview: Rough effect shown when setting a preference to Mandatory (DEC-185). _(also in `ejaab-mobile`)_ [F4.2: DEC-008, DEC-039, DEC-121]

**3. Explanations**

- M4-09 ✅ Match explanations: Sentence templates and explanation builder. [F4.3: DEC-009, DEC-102]
- M4-10 ✅ Explanation privacy check: Privacy check: no hidden fields or Mandatory preferences revealed (FR-AI-032). [F4.3: DEC-009, DEC-102]

**4. Recommendations**

- M4-11 ✅ Daily recommendation job: Daily job producing 5–10 recommendations per user. [F4.4: DEC-100]
- M4-12 ✅ Recommendations screen: Recommendations screen with explanations; "Not interested", which can be undone in settings (DEC-059). _(also in `ejaab-mobile`)_ [F4.4: DEC-100]
- M4-13 ✅ Close matches: Close matches section (DEC-185). _(also in `ejaab-mobile`)_ [F4.4: DEC-100]

**5. Shortlist**

- M4-14 ✅ Profile shortlist: Candidates, Full managers and Assistants can shortlist profiles. _(also in `ejaab-mobile`)_ [F4.5: DEC-046]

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

- **M4-02** needs the `relationship_events` table before M5 fills it. Suggestion: create the table here and test with fake rows.
