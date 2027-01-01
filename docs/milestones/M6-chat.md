# M6: Chat

|                    |                                                                                                     |
| ------------------ | --------------------------------------------------------------------------------------------------- |
| Phase              | P1: Mobile MVP, marketing site and admin                                                            |
| Previous milestone | M5                                                                                                  |
| Also needed by     | `ejaab-mobile`, `ejaab-admin` (M6-06)                                                               |
| Read               | In `docs/requirements/`: `CHAT_AND_MODERATION`, `USER_ROLES_AND_PERMISSIONS`; `TECHNICAL_DESIGN` §9 |

**Goal:** two connected users and a wali can chat in real time, with images safely moderated.

## Slices in build order

**1. Core**

- M6-01 ✅ Real-time text chat: Real-time one-to-one text chat for accepted connections. _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- M6-04 ✅ Sender labels: Sender labels for representatives (DEC-046). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- M6-02 ✅ Read receipts: Delivered and read receipts with the reciprocal setting (DEC-063). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- M6-03 ✅ Typing and online status: Typing, online and last seen, visible only to connections and switchable (DEC-063, DEC-064). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]
- M6-05 ✅ Text checks and limits: Automatic text checks and message rate limits (DEC-060, DEC-112, NFR-036). _(also in `ejaab-mobile`)_ [F6.1: DEC-064, DEC-077]

**2. More**

- M6-11 ✅ Full push notifications: Notifications for messages, invitations, reminders, verification results. _(also in `ejaab-mobile`)_ [F6.6]
- M6-06 ✅ Chat images: Image upload to temporary storage; automated moderation with the image model from M3-06; deliver, reject or send to review. _(also in `ejaab-mobile`, `ejaab-admin`)_ [F6.2: DEC-018] **Needs M3-06.**
- M6-07 ✅ Edit messages: Edit within 3 hours if unread, 15 minutes after opened; original kept. _(also in `ejaab-mobile`)_ [F6.3: DEC-074, DEC-075]
- M6-08 ✅ Archive conversation. _(also in `ejaab-mobile`)_ [F6.3: DEC-074, DEC-075]

**3. Access and states**

- M6-09 ✅ Wali chat view: Read-only wali view; disclosure to the other party before accepting. _(also in `ejaab-mobile`)_ [F6.4: DEC-036]
- M6-10 ✅ Chat profile states: Behaviour for hidden, deactivated and deleted profiles. _(also in `ejaab-mobile`)_ [F6.5: DEC-061]

## Main rules

- Save a message to the database first, then deliver it live. Offline users get a push and load it when they reconnect.
- Push text is generic: no names and no message content.
- An image is checked before delivery. A rejected image is never delivered.
- Edit within 3 hours if unread, or 15 minutes after it was opened. The original text is kept. There is no delete.
- Every message shows its real sender. Turning off read receipts also hides other people's.
- `gorilla/websocket` is already approved for this (DEC-151).

## Acceptance criteria

AC-CHT-001 to 010; AC-ROL-002; AC-INV-006. AC-CHT-005 is finished in M7, when deactivation exists.
