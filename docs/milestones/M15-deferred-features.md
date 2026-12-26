# M15: Deferred Features

|                         |                                                                                           |
| ----------------------- | ----------------------------------------------------------------------------------------- |
| Phase                   | P3: Before the free year ends                                                             |
| Previous milestone here | M14                                                                                       |
| Read                    | In `docs/requirements/`: `USER_ROLES_AND_PERMISSIONS` §5; `PRIVACY_AND_VISIBILITY` §7, §8 |

**Goal (all projects together):** a representative can manage two candidates without mixing their data, and admins can see the success metrics.

## Slices in build order

**1. Representative with several candidates**

- M15-01 Several candidates: Up to 5 candidates per representative, each with separate consent and fully separate data. [F15.1: DEC-051]

**2. Analytics dashboards**

- M15-03 Analytics dashboards: Admin dashboards with anonymous totals, including the success metrics (DEC-130). _(also in `ejaab-admin`)_ [F15.2: DEC-126]

**3. Activity log clean-up**

- M15-05 Activity log clean-up: Turn raw activity logs older than 24 months into anonymous totals. [F15.4: DEC-126]

## Main rules

- Data of different candidates never mixes, even for the same representative.
- Dashboards show totals only, never one person.
- If the iOS secure layer stops working, fall back to screenshot detection.

## Acceptance criteria

AC-ROL-010.

## Open points

- **M15-05** must be ready 24 months after launch, when the first logs reach that age.
