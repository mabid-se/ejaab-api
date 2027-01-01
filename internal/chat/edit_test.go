package chat_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var tooLate = refusal("409", "This message can no longer be edited.")

func (a *app) edit(token, chatID string, number int, text string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"text": text})
	return a.send("PATCH", chatsURL+"/"+chatID+"/messages/"+messageID(number), token, string(body))
}

// editWell expects that to work.
func (a *app) editWell(t *testing.T, token, chatID string, number int, text string) message {
	t.Helper()
	var edited message
	read(t, a.edit(token, chatID, number, text), http.StatusOK, &edited)
	if edited.Text != text {
		t.Errorf("expected the text %q, got %q", text, edited.Text)
	}
	return edited
}

// earlierTexts returns the kept texts of a message, the oldest first.
func (a *app) earlierTexts(t *testing.T, number int) string {
	t.Helper()
	return a.query(t, `SELECT coalesce(string_agg(text, ', ' ORDER BY shown_until), '') FROM message_versions WHERE message_id = $1`,
		messageID(number))
}

// AC-1 (AC-CHT-002)
func TestTheOtherSideSeesAnEditedMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	a.writeWell(t, ali, id, 1, "Salm")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage)
	a.open(t, hafsa, id, 1) // so the next message would notify her again
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)

	edited := a.editWell(t, ali, id, 1, "Salam")
	if !edited.Edited || !edited.SentByMe || edited.ID != messageID(1) || edited.receipt() != "read" {
		t.Errorf("expected the edited message, got %+v", edited)
	}
	his.expectEvent(t, eventOf(t, "message_changed", id, edited))
	edited.Mine, edited.SentByMe, edited.Receipt = false, false, nil
	hers.expectEvent(t, eventOf(t, "message_changed", id, edited))
	hers.expectNoEvent(t)

	a.expectMessages(t, hafsa, id, "Salam")
	a.expectUnread(t, hafsa, id, 0)
	if one := a.readMessages(t, hafsa, id)[0]; !one.Edited {
		t.Errorf("expected the label in the messages, got %+v", one)
	}
	if last := a.readChat(t, hafsa, id).LastMessage; !last.Edited || last.Text != "Salam" {
		t.Errorf("expected the label in the last message, got %+v", last)
	}
}

// An edit sends no notification.
func TestAnEditDoesNotNotify(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	a.writeWell(t, ali, id, 1, "Salm")
	a.notices.Expect(t, phoneOf("Hafsa")+newMessage)
	a.open(t, hafsa, id, 1)
	a.editWell(t, ali, id, 1, "Salam")
	a.notices.Expect(t)
}

// AC-8 and AC-9
func TestEveryEarlierTextIsKept(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "One")
	hers := open(t, a.serve(t), hafsa)
	for range 2 {
		if same := a.editWell(t, ali, id, 1, "One"); same.Edited {
			t.Error("expected no label, because nothing changed")
		}
	}
	hers.expectNoEvent(t)
	if got := a.earlierTexts(t, 1); got != "" {
		t.Errorf("expected no earlier text, got %q", got)
	}

	for _, text := range []string{"Two", "Three", "Four"} {
		a.editWell(t, ali, id, 1, text)
	}
	if got := a.earlierTexts(t, 1); got != "One, Two, Three" {
		t.Errorf("expected all earlier texts, got %q", got)
	}
	a.expectMessages(t, hafsa, id, "Four")

	// The app tries to send the first text again, because it got no answer. Nothing is saved twice.
	var again message
	read(t, a.write(ali, id, messageID(1), "One"), http.StatusOK, &again)
	if again.Text != "Four" || !again.Edited {
		t.Errorf("expected the message as it is now, got %+v", again)
	}
	expect(t, a.write(ali, id, messageID(1), "Something else"), http.StatusBadRequest, sendIDAgain)
}

// expectWindow checks that Ali can edit the message until this long after sending: just before it
// works, and from then on it is refused. The answers say so too.
func (a *app) expectWindow(t *testing.T, ali, chatID string, number int, window time.Duration) {
	t.Helper()
	const margin = 20 * time.Second      // the test itself takes some time
	sentAgo := func(ago time.Duration) { // moves the clock to this long after sending
		t.Helper()
		sent := a.query(t, "SELECT created_at::text FROM messages WHERE id = $1", messageID(number))
		at, err := time.Parse("2006-01-02 15:04:05.999999-07", sent)
		if err != nil {
			t.Fatal(err)
		}
		a.later = time.Until(at.Add(ago))
	}
	find := func() message {
		t.Helper()
		for _, one := range a.readMessages(t, ali, chatID) {
			if one.ID == messageID(number) {
				return one
			}
		}
		t.Fatal("expected the message")
		return message{}
	}

	sentAgo(window - margin)
	edited := a.editWell(t, ali, chatID, number, "Just in time "+window.String())
	for _, one := range []message{edited, find()} {
		if one.EditableUntil == nil || one.EditableUntil.Sub(one.SentAt.Add(window)).Abs() > time.Second {
			t.Errorf("expected it to be editable for %s after %s, got %v", window, one.SentAt, one.EditableUntil)
		}
	}
	sentAgo(window + time.Second)
	expect(t, a.edit(ali, chatID, number, "Too late"), http.StatusConflict, tooLate)
	if one := find(); one.EditableUntil != nil || one.Text == "Too late" {
		t.Errorf("expected the old text and no time, got %+v", one)
	}
}

// sentAndOpened moves the times of a message: sent this long ago, and opened so long after that.
func (a *app) sentAndOpened(t *testing.T, number int, ago, openedAfter time.Duration) {
	t.Helper()
	sentAt := time.Now().Add(-ago)
	a.exec(t, "UPDATE messages SET created_at = $2, opened_at = $3 WHERE id = $1", messageID(number), sentAt, sentAt.Add(openedAfter))
}

// AC-2 (AC-CHT-003) and AC-3 (AC-CHT-009)
func TestHowLongAMessageCanBeEdited(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	for number := 1; number <= 4; number++ {
		a.writeWell(t, ali, id, number, "Salam")
	}
	a.expectWindow(t, ali, id, 1, 3*time.Hour) // not opened
	a.later = 0
	a.open(t, hafsa, id, 2) // at once, through the real request
	a.expectWindow(t, ali, id, 2, 15*time.Minute)
	a.sentAndOpened(t, 3, 4*time.Hour, time.Hour)
	a.expectWindow(t, ali, id, 3, 75*time.Minute)
	a.sentAndOpened(t, 4, 4*time.Hour, 170*time.Minute) // 15 minutes more would be too long
	a.expectWindow(t, ali, id, 4, 3*time.Hour)
}

// AC-4: the time is the same whether she opened it or not.
func TestTheTimeToEditDoesNotShowThatAMessageWasOpened(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	number := 0
	for _, who := range []string{ali, hafsa} {
		a.switchReceipts(t, who, false)
		a.writeWell(t, ali, id, number+1, "Not opened")
		a.writeWell(t, ali, id, number+2, "Opened")
		a.sentAndOpened(t, number+2, time.Hour, 10*time.Minute)
		a.expectWindow(t, ali, id, number+1, 15*time.Minute)
		a.expectWindow(t, ali, id, number+2, 15*time.Minute)
		number += 2
		a.later = 0
		a.switchReceipts(t, who, true)
	}
}

// AC-5
func TestOnlyTheAccountThatSentAMessageEditsIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Sara", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	other := a.connect(t, bilal, sara, "Sara").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	a.writeWell(t, ali, id, 1, "From Ali")
	a.writeWell(t, farhan, id, 2, "From Farhan")
	a.writeWell(t, bilal, other, 3, "From Bilal")

	for _, c := range []struct {
		token, chat string
		number      int
		status      int
		body        string
	}{
		{farhan, id, 1, http.StatusNotFound, noSuchMessage},
		{ali, id, 2, http.StatusNotFound, noSuchMessage},
		{hafsa, id, 1, http.StatusNotFound, noSuchMessage},
		{bilal, id, 3, http.StatusNotFound, chatNotFound},
		{ali, id, 3, http.StatusNotFound, noSuchMessage}, // of another chat
		{ali, id, 99, http.StatusNotFound, noSuchMessage},
		{"", id, 1, http.StatusUnauthorized, logInAgain},
	} {
		expect(t, a.edit(c.token, c.chat, c.number, "Changed"), c.status, c.body)
	}
	expect(t, a.send("PATCH", chatsURL+"/"+id+"/messages/not-an-id", ali, `{"text":"Changed"}`), http.StatusNotFound, noSuchMessage)
	a.expectMessages(t, hafsa, id, "From Farhan", "From Ali")

	// Only the sender learns until when.
	for _, c := range []struct {
		token string
		want  [2]bool // Farhan's message, then Ali's
	}{{ali, [2]bool{false, true}}, {farhan, [2]bool{true, false}}, {hafsa, [2]bool{false, false}}} {
		messages := a.readMessages(t, c.token, id)
		if got := [2]bool{messages[0].EditableUntil != nil, messages[1].EditableUntil != nil}; got != c.want {
			t.Errorf("expected times %v, got %v", c.want, got)
		}
	}
	if edited := a.editWell(t, farhan, id, 2, "Changed"); edited.label() != "mine, by me, Farhan Ahmed (brother)" {
		t.Errorf("expected Farhan's label, got %q", edited.label())
	}
	a.editWell(t, ali, id, 1, "Changed too")

	// Later he represents the other side. What he wrote for Ali is not his any more.
	a.exec(t, "UPDATE representative_links SET candidate_id = $1", a.id(t, "Hafsa"))
	expect(t, a.edit(farhan, id, 2, "For Hafsa"), http.StatusNotFound, noSuchMessage)
	if one := a.readMessages(t, farhan, id)[0]; one.EditableUntil != nil {
		t.Errorf("expected no time, got %+v", one)
	}
}

// AC-6
func TestWhoMayNotWriteMayNotEdit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	a.writeWell(t, farhan, with.ChatID, 1, "From Farhan")
	a.writeWell(t, ali, with.ChatID, 2, "From Ali")
	expectNoTime := func(token string) {
		t.Helper()
		for _, one := range append(a.readMessages(t, token, with.ChatID), *a.readChat(t, token, with.ChatID).LastMessage) {
			if one.EditableUntil != nil {
				t.Errorf("expected no time, got %+v", one)
			}
		}
	}

	a.exec(t, "UPDATE representative_links SET permissions = '{read_conversations}'")
	expect(t, a.edit(farhan, with.ChatID, 1, "Changed"), http.StatusForbidden, noPermission)
	expectNoTime(farhan)
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")
	expect(t, a.edit(ali, with.ChatID, 2, "Changed"), http.StatusForbidden, refusal("403", "Please verify your identity first."))
	expectNoTime(ali)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
	a.end(t, hafsa, with)
	expect(t, a.edit(ali, with.ChatID, 2, "Changed"), http.StatusConflict, chatEnded)
	expectNoTime(ali)
	a.expectMessages(t, hafsa, with.ChatID, "From Ali", "From Farhan")
}

// AC-7
func TestAnEditedTextHasTheSameRules(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "Salam")
	for _, wrong := range []string{"", " \n ", strings.Repeat("م", 2001)} {
		expect(t, a.edit(ali, id, 1, wrong), http.StatusBadRequest, wrongText)
	}
	expect(t, a.edit(ali, id, 1, "Look: bit.ly/abc"), http.StatusBadRequest, noLinks)
	expect(t, a.send("PATCH", chatsURL+"/"+id+"/messages/"+messageID(1), ali, "{"), http.StatusBadRequest, unreadableBody)
	a.expectMessages(t, hafsa, id, "Salam")
	if got := a.earlierTexts(t, 1); got != "" {
		t.Errorf("expected no earlier text, got %q", got)
	}
}

// An edit counts as a message (M6-05).
func TestEditsCountForTheLimits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.wrote(t, "Ali", id, 27, 0)
	a.writeWell(t, ali, id, 1, "One")
	a.editWell(t, ali, id, 1, "Two")
	a.editWell(t, ali, id, 1, "Three")
	expect(t, a.edit(ali, id, 1, "Four"), http.StatusTooManyRequests, tooFast)
	expect(t, a.write(ali, id, messageID(2), "New"), http.StatusTooManyRequests, tooFast)
	a.editWell(t, ali, id, 1, "Three") // nothing changes, so it doesn't count
	a.writeWell(t, hafsa, id, 3, "Mine still works")

	a.later = time.Minute
	a.wrote(t, "Ali", id, 969, 2*time.Hour) // 999 with the 30 from before
	a.editWell(t, ali, id, 1, "Four")
	expect(t, a.edit(ali, id, 1, "Five"), http.StatusTooManyRequests, tooMany)
}
