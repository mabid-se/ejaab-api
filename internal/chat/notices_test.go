package chat_test

import (
	"testing"
)

const newMessage = ": You have a new message."

// phoneOf is the push token of the phone that install registers.
func phoneOf(name string) string { return "ExponentPushToken[fake-" + name + "]" }

// install registers a phone for notifications.
func (a *app) install(t *testing.T, name string) {
	t.Helper()
	a.exec(t, `WITH login AS (
			INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
			SELECT id, $1::text::bytea, now() + interval '1 day' FROM accounts WHERE email = $1::text RETURNING id)
		INSERT INTO push_tokens (token, session_id) SELECT $2, id FROM login`, email(name), phoneOf(name))
}

// connected returns Ali and Hafsa, each with a phone, and the ID of their chat. The
// notifications about the invitation are already out of the way.
func (a *app) connected(t *testing.T) (ali, hafsa, chatID string) {
	t.Helper()
	ali, hafsa = a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.install(t, "Ali")
	a.install(t, "Hafsa")
	chatID = a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.notices.Expect(t, phoneOf("Hafsa")+": You have a new invitation.", phoneOf("Ali")+": An invitation was accepted.")
	return ali, hafsa, chatID
}

// AC-1
func TestAMessageNotifiesWhoeverHasTheAppClosed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	a.writeWell(t, ali, id, 1, "Salam")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage)
	a.writeWell(t, hafsa, id, 2, "Salam")
	a.notices.Expect(t, phoneOf("Ali")+newMessage)
}

// AC-2
func TestAnOpenAppGetsNoNotification(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	a.exec(t, `WITH login AS (
			INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
			SELECT id, 'second', now() + interval '1 day' FROM accounts WHERE email = $1 RETURNING id)
		INSERT INTO push_tokens (token, session_id) SELECT 'ExponentPushToken[fake-second]', id FROM login`, email("Hafsa"))
	hafsaPhone := open(t, a.serve(t), hafsa) // one of her two phones
	sent := a.writeWell(t, ali, id, 1, "Salam")
	hafsaPhone.expectEvent(t, event(t, id, sent, false))
	a.notices.Expect(t)
}

// AC-3
func TestOneNotificationUntilTheChatIsOpened(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	sara := a.candidate(t, "Sara", "female")
	withSara := a.connect(t, sara, ali, "Ali").ChatID
	a.notices.Expect(t, phoneOf("Ali")+": You have a new invitation.", email("Sara")+": An invitation was accepted.")

	for number := 1; number <= 10; number++ {
		a.writeWell(t, hafsa, id, number, "Salam")
	}
	a.notices.Expect(t, phoneOf("Ali")+newMessage)
	a.writeWell(t, sara, withSara, 11, "Salam") // another chat
	a.notices.Expect(t, phoneOf("Ali")+newMessage)

	// Loading the list of chats is not opening one.
	a.expectChats(t, ali, "Sara open, card, 1 unread, last: Salam", "Hafsa open, card, 10 unread, last: Salam")
	a.writeWell(t, hafsa, id, 12, "Salam")
	a.notices.Expect(t)

	expect(t, a.send("POST", chatsURL+"/"+id+"/read", ali, `{"messageId":"`+messageID(12)+`"}`), 204, "")
	a.writeWell(t, hafsa, id, 13, "Salam")
	a.writeWell(t, sara, withSara, 14, "Salam") // this chat is still not opened
	a.notices.Expect(t, phoneOf("Ali")+newMessage)

	a.exec(t, "UPDATE chat_members SET notified_at = notified_at - interval '23 hours'")
	a.writeWell(t, hafsa, id, 15, "Salam")
	a.notices.Expect(t)
	a.exec(t, "UPDATE chat_members SET notified_at = notified_at - interval '1 hour'")
	a.writeWell(t, hafsa, id, 16, "Salam")
	a.writeWell(t, hafsa, id, 17, "Salam")
	a.notices.Expect(t, phoneOf("Ali")+newMessage)
}

// AC-4
func TestOnlyARepresentativeWhoMayWriteIsNotified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	farhan := a.represent(t, "Farhan", "Hafsa", "full_manager", "send_messages", "read_conversations")
	a.represent(t, "Omar", "Hafsa", "full_manager", "read_conversations")
	a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	a.represent(t, "Sana", "Ali", "full_manager", "send_messages", "read_conversations") // the sender's own side
	for _, name := range []string{"Farhan", "Omar", "Usman", "Sana"} {
		a.install(t, name)
	}
	a.writeWell(t, ali, id, 1, "Salam")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage, phoneOf("Farhan")+newMessage)

	// Each has their own rule of one notification, and their own side never gets one.
	expect(t, a.send("POST", chatsURL+"/"+id+"/read", hafsa, `{"messageId":"`+messageID(1)+`"}`), 204, "")
	a.writeWell(t, ali, id, 2, "Salam")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage)
	a.writeWell(t, farhan, id, 3, "Salam")
	a.notices.Expect(t, phoneOf("Ali")+newMessage, phoneOf("Sana")+newMessage)
}

// AC-5
func TestWithoutAPhoneOneEmailIsSent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _, id := a.connected(t)
	a.exec(t, "DELETE FROM push_tokens")
	a.writeWell(t, ali, id, 1, "Salam")
	a.writeWell(t, ali, id, 2, "Are you there?")
	a.notices.Expect(t, email("Hafsa")+newMessage)
}

// AC-6: messages that came while the switch was off don't hold back the first one after it.
func TestSwitchingMessagesOnAgainWorksAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _, id := a.connected(t)
	a.exec(t, "UPDATE accounts SET notify_messages = false")
	a.writeWell(t, ali, id, 1, "Salam")
	a.notices.Expect(t)
	a.exec(t, "UPDATE accounts SET notify_messages = true")
	a.writeWell(t, ali, id, 2, "Are you there?")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage)
}
