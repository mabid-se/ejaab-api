# M6: Chat

| | |
|---|---|
| Phase | C. Meeting and talking |
| Previous milestone | M5 |
| Also needed by | `ejaab-mobile`, `ejaab-admin` (S6.2.1) |
| Read | In `docs/requirements/`: `CHAT_AND_MODERATION`, `USER_ROLES_AND_PERMISSIONS`; `TECHNICAL_DESIGN` §9 |

**Goal:** two connected users and a wali can chat in real time, with images safely moderated.

## Slices in build order

**1. Core**
- S6.1.1 Real-time one-to-one text chat for accepted connections. _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- S6.1.4 Sender labels for representatives (DEC-046). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- S6.1.2 Delivered and read receipts with the reciprocal setting (DEC-063). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- S6.1.3 Typing, online and last seen, visible only to connections and switchable (DEC-063, DEC-064). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]

**2. More**
- S6.6.1 Notifications for messages, invitations, reminders, verification results. _(also in `ejaab-mobile`)_ [F6.6]
- S6.2.1 Image upload to temporary storage; automated moderation with the image model from S3.2.3; deliver, reject or send to review. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F6.2: DEC-018] **Needs S3.2.3.**
- S6.3.1 Edit within 3 hours if unread, 15 minutes after opened; original kept. _(also in `ejaab-mobile`)_ [F6.3: DEC-074, DEC-075]
- S6.3.2 Archive conversation. _(also in `ejaab-mobile`)_ [F6.3: DEC-074, DEC-075]

**3. Access and states**
- S6.4.1 Read-only wali view; disclosure to the other party before accepting. _(also in `ejaab-mobile`)_ [F6.4: DEC-036]
- S6.5.1 Behaviour for hidden, deactivated and deleted profiles. _(also in `ejaab-mobile`)_ [F6.5: DEC-061]

## Main rules

- Save a message to the database first, then deliver it live. Offline users get a push and load it when they reconnect.
- Push text is generic: no names and no message content.
- An image is checked before delivery. A rejected image is never delivered.
- Edit within 3 hours if unread, or 15 minutes after it was opened. The original text is kept. There is no delete.
- Every message shows its real sender. Turning off read receipts also hides other people's.
- `gorilla/websocket` is already approved for this (DEC-151).

## Acceptance criteria

AC-CHT-001 to 010; AC-ROL-002; AC-INV-006. AC-CHT-005 is finished in M7, when deactivation exists.

## Open points

- **Text scanning:** DEC-060 says chat text is scanned automatically, but only images have a slice.
- **Hiding a profile globally:** S6.5.1 covers how chat behaves, but no slice clearly builds the hide setting itself.
- **Rate limiting on messages (NFR-036):** suggestion: include it in S6.1.1.
