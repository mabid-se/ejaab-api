# M6-06 Chat images: notes

Spec: `docs/specs/M6-06-chat-images.spec.md`.

## Questions and answers

None while building. The owner's answers of 2027-01-01 are in the spec.

## Decided without asking (2027-01-02)

- **Approved, but the chat was closed:** the sender sees `rejected`, because the app knows only three statuses. The database keeps it apart as `not_delivered`, so M7 doesn't count it against the sender. It is not delivered later either.
- **Paused for one side counts as paused:** the image is not delivered if either of the two is unavailable when the moderator approves it.
- **An image counts as a message** for the limits of 30 a minute and 1,000 a day, at the time it was sent.
- **Archive:** only a delivered image brings a chat back from the archive. Otherwise the other side would notice something.
- **Receipt:** an image that is not delivered always says `sent`, also after later messages were read.
- **Audit log:** it has the ID of the image, not of the person.
- **Queue:** an image stays in the queue when the chat ended or the sender was deleted. Approving it then delivers nothing.
- **No notification** tells the sender what a moderator decided. The open app shows it at once.
- **File names** are made by the server. The app knows the ID of the message, so a second upload with the same ID could otherwise replace a picture that was checked.
