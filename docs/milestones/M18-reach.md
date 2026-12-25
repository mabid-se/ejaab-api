# M18: Reach

| | |
|---|---|
| Phase | P4: Growth |
| Previous milestone here | M17 |
| Read | In `docs/requirements/`: `SECURITY_AND_COMPLIANCE` §1a; `NON_FUNCTIONAL_REQUIREMENTS` §6 |

**Goal (all projects together):** a user can use the whole app in Urdu and log in with a phone number.

## Slices in build order

**1. More languages**
- S18.1.1 Urdu, including explanations, emails and notifications. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.1: DEC-110, DEC-125]
- S18.1.2 Arabic, including explanations, emails and notifications. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.1: DEC-110, DEC-125]

**2. Paid messaging**
- S18.2.1 Login code by SMS or WhatsApp. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.2]
- S18.2.2 Consent link sent by SMS or WhatsApp. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.2]

## Main rules

- Text comes from translation files; no screen is rewritten for a language.
- Urdu and Arabic run right-to-left.
- Every paid message has a rate limit, because each one costs money.

## Acceptance criteria

NFR-052, plus criteria written in the specs.

## Owner needs to provide

- A reviewed translation for each language
- A budget and provider for SMS or WhatsApp messages
