# M18: Reach

|                         |                                                                                          |
| ----------------------- | ---------------------------------------------------------------------------------------- |
| Phase                   | P4: Growth                                                                               |
| Previous milestone here | M17                                                                                      |
| Read                    | In `docs/requirements/`: `SECURITY_AND_COMPLIANCE` §1a; `NON_FUNCTIONAL_REQUIREMENTS` §6 |

**Goal (all projects together):** a user can use the whole app in Urdu and log in with a phone number.

## Slices in build order

**1. More languages**

- M18-01 Urdu language: Urdu, including explanations, emails and notifications. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.1: DEC-110, DEC-125]
- M18-02 Arabic language: Arabic, including explanations, emails and notifications. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.1: DEC-110, DEC-125]

**2. Paid messaging**

- M18-03 Phone login code: Login code by SMS or WhatsApp. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.2]
- M18-04 Phone consent link: Consent link sent by SMS or WhatsApp. _(also in `ejaab-mobile`, `ejaab-web`)_ [F18.2]

## Main rules

- Text comes from translation files; no screen is rewritten for a language.
- Urdu and Arabic run right-to-left.
- Every paid message has a rate limit, because each one costs money.

## Acceptance criteria

NFR-052, plus criteria written in the specs.

## Owner needs to provide

- A reviewed translation for each language
- A budget and provider for SMS or WhatsApp messages
