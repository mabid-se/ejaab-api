package chat_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

const chatPrivacyURL = "/api/v1/profile/privacy/chat"

// receiptsEvent is the event that a side's own messages up to this one are delivered or read.
func receiptsEvent(chatID string, number int, receipt string) string {
	return `{"chatId":"` + chatID + `","messageId":"` + messageID(number) + `","receipt":"` + receipt + `","type":"receipts"}`
}

func (a *app) markRead(token, chatID, messageID string) *httptest.ResponseRecorder {
	return a.send("POST", chatsURL+"/"+chatID+"/read", token, `{"messageId":"`+messageID+`"}`)
}

// open marks everything up to this message as read.
func (a *app) open(t *testing.T, token, chatID string, number int) {
	t.Helper()
	expect(t, a.markRead(token, chatID, messageID(number)), http.StatusNoContent, "")
}

func (a *app) switchReceipts(t *testing.T, token string, on bool) {
	t.Helper()
	expect(t, a.send("PUT", chatPrivacyURL, token, fmt.Sprintf(`{"readReceipts":%t}`, on)), http.StatusNoContent, "")
}

func (m message) receipt() string {
	if m.Receipt == nil {
		return "none"
	}
	return *m.Receipt
}

// expectReceipts checks the receipt of each message, the newest first, and that the last
// message of the chat has the same one. Reading also delivers the messages of the other side.
func (a *app) expectReceipts(t *testing.T, token, chatID string, want ...string) {
	t.Helper()
	var got []string
	for _, one := range a.readMessages(t, token, chatID) {
		got = append(got, one.receipt())
	}
	if !slices.Equal(got, want) {
		t.Errorf("expected the receipts %q, got %q", want, got)
	}
	if last := a.readChat(t, token, chatID).LastMessage.receipt(); last != want[0] {
		t.Errorf("expected the last message to be %q, got %q", want[0], last)
	}
}

func (a *app) expectUnread(t *testing.T, token, chatID string, want int) {
	t.Helper()
	if got := a.readChat(t, token, chatID).Unread; got != want {
		t.Errorf("expected %d unread, got %d", want, got)
	}
}

// AC-1 and AC-6
func TestTheSenderSeesDeliveredAndThenRead(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)

	// She is offline, and then her app loads the chats.
	if got := a.writeWell(t, ali, id, 1, "One").receipt(); got != "sent" {
		t.Errorf("expected sent, got %q", got)
	}
	a.expectReceipts(t, ali, id, "sent")
	his := open(t, server, ali)
	a.expectChats(t, hafsa, "Ali open, card, 1 unread, last: One")
	his.expectEvent(t, receiptsEvent(id, 1, "delivered"))
	a.expectReceipts(t, ali, id, "delivered")

	// She loads the messages of the chat.
	his.expectEvent(t, event(t, id, a.writeWell(t, ali, id, 2, "Two"), true))
	a.expectMessages(t, hafsa, id, "Two", "One")
	his.expectEvent(t, receiptsEvent(id, 2, "delivered"))

	// She is online. The answer to him already says so, in case it arrives after the event.
	hers := open(t, server, hafsa)
	sent := a.writeWell(t, ali, id, 3, "Three")
	if sent.receipt() != "delivered" {
		t.Errorf("expected delivered, got %q", sent.receipt())
	}
	hers.expectEvent(t, event(t, id, sent, false))
	his.expectEvent(t, event(t, id, sent, true))
	his.expectEvent(t, receiptsEvent(id, 3, "delivered"))
	a.expectReceipts(t, ali, id, "delivered", "delivered", "delivered")

	// She opens the second one, then all.
	a.open(t, hafsa, id, 2)
	his.expectEvent(t, receiptsEvent(id, 2, "read"))
	a.expectReceipts(t, ali, id, "delivered", "read", "read")
	a.expectUnread(t, hafsa, id, 1)
	a.open(t, hafsa, id, 3)
	his.expectEvent(t, receiptsEvent(id, 3, "read"))
	opened := a.query(t, "SELECT opened_at::text FROM messages WHERE id = $1", messageID(1))

	// It never goes back, and nothing new happens.
	a.open(t, hafsa, id, 1)
	a.open(t, hafsa, id, 3)
	his.expectNoEvent(t)
	a.expectReceipts(t, ali, id, "read", "read", "read")
	a.expectReceipts(t, hafsa, id, "none", "none", "none")
	a.expectUnread(t, hafsa, id, 0)
	if again := a.query(t, "SELECT opened_at::text FROM messages WHERE id = $1", messageID(1)); again != opened {
		t.Errorf("expected the first time %s, got %s", opened, again)
	}
	// A second try of the app gets the receipt of now.
	read(t, a.write(ali, id, messageID(3), "Three"), http.StatusOK, &sent)
	if sent.receipt() != "read" {
		t.Errorf("expected read, got %q", sent.receipt())
	}
}

// AC-6: the newest message on her screen can be her own.
func TestReadingUpToAnOwnMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, hafsa, id, 1, "From Hafsa")
	a.open(t, hafsa, id, 1) // nothing from him yet
	a.expectReceipts(t, hafsa, id, "sent")
	a.writeWell(t, ali, id, 2, "From Ali")
	a.writeWell(t, hafsa, id, 3, "From Hafsa again")
	his := open(t, a.serve(t), ali)
	a.open(t, hafsa, id, 3)
	his.expectEvent(t, receiptsEvent(id, 2, "delivered")) // her app had not loaded it in another way
	his.expectEvent(t, receiptsEvent(id, 2, "read"))
	a.expectUnread(t, hafsa, id, 0)
	a.expectReceipts(t, ali, id, "none", "read", "none")
}

// AC-2, and the own unread number of AC-7
func TestOnlyTheCandidateCountsForReceipts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his := open(t, server, ali)
	tokens := []string{
		a.represent(t, "Farhan", "Hafsa", "full_manager", "read_conversations"),
		a.represent(t, "Usman", "Hafsa", "wali", "read_conversations"),
	}
	for _, token := range tokens {
		open(t, server, token)
	}
	his.expectNoEvent(t)
	his.expectEvent(t, event(t, id, a.writeWell(t, ali, id, 1, "Salam"), true))
	for _, token := range tokens {
		a.expectUnread(t, token, id, 1)
		a.open(t, token, id, 1)
		a.expectUnread(t, token, id, 0)
	}
	his.expectNoEvent(t)
	a.expectReceipts(t, ali, id, "sent")
	a.expectUnread(t, hafsa, id, 1)
	a.open(t, hafsa, id, 1)
	a.expectReceipts(t, ali, id, "read")
}

// AC-3 (FR-CHT-042), AC-4, AC-5 and AC-8: all four combinations of the switch
func TestReadIsShownOnlyWhenBothHaveItOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "read_conversations")
	a.writeWell(t, ali, id, 1, "From Ali")
	a.writeWell(t, hafsa, id, 2, "From Hafsa")
	a.open(t, ali, id, 2)
	a.open(t, hafsa, id, 2)
	a.expectReceipts(t, ali, id, "none", "read") // nobody has chosen yet

	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)
	number := 2
	for _, c := range []struct{ ali, hafsa bool }{{true, false}, {false, false}, {false, true}, {true, true}} {
		a.switchReceipts(t, ali, c.ali)
		a.switchReceipts(t, hafsa, c.hafsa)
		want := "delivered"
		if c.ali && c.hafsa {
			want = "read"
		}
		// Older messages follow the switch.
		a.expectReceipts(t, ali, id, slices.Concat(slices.Repeat([]string{want}, number-2), []string{"none", want})...)
		a.expectReceipts(t, farhan, id, slices.Concat(slices.Repeat([]string{want}, number-2), []string{"none", want})...)
		a.expectReceipts(t, hafsa, id, slices.Concat(slices.Repeat([]string{"none"}, number-2), []string{want, "none"})...)

		// A new message is always delivered.
		number++
		sent := a.writeWell(t, ali, id, number, "New")
		hers.expectEvent(t, event(t, id, sent, false))
		his.expectEvent(t, event(t, id, sent, true))
		his.expectEvent(t, receiptsEvent(id, number, "delivered"))
		a.open(t, hafsa, id, number)
		hers.expectEvent(t, `{"chatId":"`+id+`","type":"chat_changed"}`)
		if want == "read" {
			his.expectEvent(t, receiptsEvent(id, number, "read"))
		} else {
			his.expectNoEvent(t)
		}
	}
	a.expectReceipts(t, ali, id, "read", "read", "read", "read", "none", "read")
}

// AC-4: reading also delivers, when the app had not loaded the message in another way.
func TestReadingWithReceiptsOffSaysDelivered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.switchReceipts(t, hafsa, false)
	a.writeWell(t, ali, id, 1, "Salam")
	his := open(t, a.serve(t), ali)
	a.open(t, hafsa, id, 1)
	his.expectEvent(t, receiptsEvent(id, 1, "delivered"))
	his.expectNoEvent(t)
}

// AC-7
func TestReadingCountsOnEveryPhoneOfTheAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "read_conversations")
	a.writeWell(t, hafsa, id, 1, "Salam")
	server := a.serve(t)
	other, brother := open(t, server, ali), open(t, server, farhan)
	a.expectUnread(t, ali, id, 1)
	a.open(t, ali, id, 1)
	other.expectEvent(t, `{"chatId":"`+id+`","type":"chat_changed"}`) // so it loads the number again
	a.expectUnread(t, ali, id, 0)
	a.expectUnread(t, farhan, id, 1)
	brother.expectNoEvent(t)
}

func TestWhoCanMarkMessagesAsRead(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Sara", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "Salam")
	a.writeWell(t, bilal, a.connect(t, bilal, sara, "Sara").ChatID, 2, "Salam")
	assistant := a.represent(t, "Sana", "Hafsa", "assistant", "browse")
	newcomer := a.signUp(t, "New", "candidate")
	for _, c := range []struct {
		token, chat, message string
		status               int
		body                 string
	}{
		{bilal, id, messageID(1), http.StatusNotFound, chatNotFound},
		{hafsa, nobody, messageID(1), http.StatusNotFound, chatNotFound},
		{"", id, messageID(1), http.StatusUnauthorized, logInAgain},
		{assistant, id, messageID(1), http.StatusForbidden, noPermission},
		{newcomer, id, messageID(1), http.StatusConflict, noProfile},
		{hafsa, id, messageID(2), http.StatusNotFound, noSuchMessage}, // of another chat
		{hafsa, id, nobody, http.StatusNotFound, noSuchMessage},
		{hafsa, id, "not-an-id", http.StatusNotFound, noSuchMessage},
		{hafsa, id, "", http.StatusNotFound, noSuchMessage},
	} {
		expect(t, a.markRead(c.token, c.chat, c.message), c.status, c.body)
	}
	expect(t, a.send("POST", chatsURL+"/"+id+"/read", hafsa, "{"), http.StatusBadRequest, unreadableBody)
	a.expectReceipts(t, ali, id, "sent")

	// Reading needs no verification for the candidate.
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Hafsa'")
	a.open(t, hafsa, id, 1)
	a.expectReceipts(t, ali, id, "read")
}
