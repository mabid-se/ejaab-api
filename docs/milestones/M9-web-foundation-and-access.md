# M9: Web Foundation and Access

|                         |                                                                                     |
| ----------------------- | ----------------------------------------------------------------------------------- |
| Phase                   | P2: User web app                                                                    |
| Previous milestone here | M8                                                                                  |
| Read                    | In `docs/requirements/`: `SECURITY_AND_COMPLIANCE` §1a; `PRIVACY_AND_VISIBILITY` §8 |

**Goal (all projects together):** a user can sign up and log in on ejaab.app by all three methods.

## Slices in build order

**1. Web login**

- M9-03 Web Google and Apple: Google and Apple login in the browser. _(also in `ejaab-web`)_ [F9.2: DEC-106]

**2. Guest tracking**

- M9-06 Guest tracking: Record website visitor activity, only after consent (DEC-181). _(also in `ejaab-web`)_ [F9.3: DEC-128]

## Main rules

- The server checks Google and Apple proofs for the web app as well as for mobile.
- A visitor event is stored only with consent; safety events do not need it.

## Acceptance criteria

Written in the specs, from the requirement files above.

## Owner needs to provide

- Go-ahead to start P2, after the mobile launch
