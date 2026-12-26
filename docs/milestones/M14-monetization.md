# M14: Monetization

|                         |                                                                       |
| ----------------------- | --------------------------------------------------------------------- |
| Phase                   | P3: Before the free year ends                                         |
| Previous milestone here | M13                                                                   |
| Read                    | In `docs/requirements/`: `MONETIZATION`; `SECURITY_AND_COMPLIANCE` §3 |

**Goal (all projects together):** AC-MON-001 to 004 pass and a real purchase works in each store and on the web.

## Slices in build order

**1. Subscriptions in the apps**

- M14-01 Subscription record: Subscription record that belongs to the candidate and is shared by the representatives. [F14.1: DEC-115, DEC-116, DEC-118]
- M14-02 In-app purchases: Buy and restore Premium with Apple and Google in-app purchases, priced per country. _(also in `ejaab-mobile`)_ [F14.1: DEC-115, DEC-116, DEC-118]
- M14-03 Renewals and refunds: Renewals, cancellations and refunds reported by the stores. [F14.1: DEC-115, DEC-116, DEC-118]
- M14-04 Subscription after deletion: Subscription kept through account deletion and restore, with the store billing warning (DEC-080, DEC-082). _(also in `ejaab-mobile`)_ [F14.1: DEC-115, DEC-116, DEC-118]

**2. Web subscriptions**

- M14-05 Web Premium purchase: Buy Premium on the web through the chosen payment gateway. _(also in `ejaab-web`)_ [F14.2: OQ-029]
- M14-06 Web refunds and receipts: Web refunds, tax and receipts. _(also in `ejaab-web`)_ [F14.2: OQ-029]

**3. Free and Premium limits**

- M14-07 Free and Premium limits: Separate Free and Premium limits, changed by admins without an app release. _(also in `ejaab-admin`)_ [F14.3: DEC-117]
- M14-08 Contact-view counting: Contact-view counting; viewing the same profile again is free. _(also in `ejaab-mobile`, `ejaab-web`)_ [F14.3: DEC-117]
- M14-09 Advanced search filters: Advanced search filters for Premium. _(also in `ejaab-mobile`, `ejaab-web`)_ [F14.3: DEC-117]
- M14-10 Priority support: Priority support for Premium. _(also in `ejaab-admin`)_ [F14.3: DEC-117]
- M14-11 Plan screen: what is included and what is left. _(also in `ejaab-mobile`, `ejaab-web`)_ [F14.3: DEC-117]

**4. Move from free to paid**

- M14-12 Free Premium month: One free month of Premium for every existing user, and for new users from sign-up. _(also in `ejaab-mobile`, `ejaab-web`)_ [F14.4: DEC-113, DEC-114]
- M14-13 Founding-member discount. _(also in `ejaab-mobile`, `ejaab-web`)_ [F14.4: DEC-113, DEC-114]

## Main rules

- Safety, privacy, verification, wali, block and report are never paid (BR-MON-014).
- A subscription belongs to the candidate and covers all of their representatives, for that candidate only.
- In the free year, everyone has Premium limits (BR-MON-011).
- Limits are admin settings. No paid profile boosts.
- A contact view still respects the phone privacy setting and the invitation filter.

## Acceptance criteria

AC-MON-001 to 004.

## Owner needs to provide

- Web payment gateway (OQ-029), store fee programmes and prices per country

## Open points

- **"Advanced filters"** (M14-09): which filters are Premium is not decided.
- **"Priority support"** (M14-10): what the user gets, and how support requests arrive, is not decided.
