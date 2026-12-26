# M12: Web Chat

|                         |                                                                          |
| ----------------------- | ------------------------------------------------------------------------ |
| Phase                   | P2: User web app                                                         |
| Previous milestone here | M10                                                                      |
| Read                    | In `docs/requirements/`: `CHAT_AND_MODERATION`; `PRIVACY_AND_VISIBILITY` |

**Goal (all projects together):** a web user and a mobile user can chat with each other in real time.

## Slices in build order

**1. Chat in the browser**

- M12-01 Chat WebSocket login: Safe browser login for the chat WebSocket (DEC-190). _(also in `ejaab-web`)_ [F12.1: DEC-064]

**2. Web notifications**

- M12-05 Email notifications. _(also in `ejaab-web`)_ [F12.2: DEC-183]
- M12-06 Browser notifications. _(also in `ejaab-web`)_ [F12.2: DEC-183]

## Main rules

- The browser proves who it is without putting a long-lived token in the web address.
- Notification text is generic: no names and no message content.

## Acceptance criteria

Written in the specs, from the requirement files above.
