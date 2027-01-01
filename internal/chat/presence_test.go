package chat_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type presence struct {
	Online     bool
	LastSeenAt *time.Time
}

// text writes what a user sees: "online", "last seen", "never seen", or "hidden" for null.
func (p *presence) text() string {
	switch {
	case p == nil:
		return "hidden"
	case p.Online && p.LastSeenAt == nil:
		return "online"
	case p.Online:
		return "online with a time" // never right
	case p.LastSeenAt == nil:
		return "never seen"
	case time.Since(*p.LastSeenAt).Abs() > time.Minute:
		return "last seen at a wrong time"
	}
	return "last seen"
}

// expectPresence checks what this user sees about the other person when the app loads the chat.
func (a *app) expectPresence(t *testing.T, token, chatID, want string) {
	t.Helper()
	res := a.send("GET", chatsURL+"/"+chatID, token, "")
	var one struct{ Presence *presence }
	read(t, res, http.StatusOK, &one)
	if got := one.Presence.text(); got != want || !strings.Contains(res.Body.String(), `"presence":`) {
		t.Errorf("expected %q, got %q in %s", want, got, res.Body)
	}
}

// expectPresence waits for one presence event about this chat.
func (p *phone) expectPresence(t *testing.T, chatID, want string) {
	t.Helper()
	select {
	case data := <-p.presence:
		var event struct {
			ChatID   string
			Presence *presence
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatal(err)
		}
		if got := event.Presence.text(); got != want || event.ChatID != chatID || !strings.Contains(data, `"presence":`) {
			t.Errorf("expected %q in the chat %s, got %q in %s", want, chatID, got, data)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("expected the presence %q, got none", want)
	}
}

func (p *phone) expectNoPresence(t *testing.T) {
	t.Helper()
	select {
	case got := <-p.presence:
		t.Errorf("expected no presence, got %s", got)
	case <-time.After(300 * time.Millisecond):
	}
}

func (p *phone) say(t *testing.T, text string) {
	t.Helper()
	if err := p.conn.WriteMessage(websocket.TextMessage, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func (p *phone) typeIn(t *testing.T, chatID string) {
	t.Helper()
	p.say(t, `{"type":"typing","chatId":"`+chatID+`"}`)
}

// typeInVain types, and waits until the server has handled it: it answers a ping only after
// everything that came before.
func (p *phone) typeInVain(t *testing.T, chatID string) {
	t.Helper()
	p.typeIn(t, chatID)
	if err := p.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.pongs:
	case <-time.After(10 * time.Second):
		t.Fatal("expected an answer to the ping")
	}
}

// typingEvent is the event that someone types. sentBy is JSON.
func typingEvent(chatID, sentBy string) string {
	return `{"chatId":"` + chatID + `","sentBy":` + sentBy + `,"type":"typing"}`
}

func (a *app) switchChat(t *testing.T, token string, readReceipts, onlineStatus bool) {
	t.Helper()
	body := fmt.Sprintf(`{"readReceipts":%t,"onlineStatus":%t}`, readReceipts, onlineStatus)
	expect(t, a.send("PUT", chatPrivacyURL, token, body), http.StatusNoContent, "")
}

// AC-1 and AC-7
func TestTheOtherSeesOnlineAndThenLastSeen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his := open(t, server, ali)
	a.expectPresence(t, ali, id, "never seen")

	hers := open(t, server, hafsa)
	his.expectPresence(t, id, "online")
	a.expectPresence(t, ali, id, "online")
	// Saved already, in case the server stops now.
	if got := a.query(t, "SELECT (last_seen_at > now() - interval '1 minute')::text FROM candidates WHERE first_name = 'Hafsa'"); got != "true" {
		t.Errorf("expected the time to be saved, got %s", got)
	}

	// A second phone changes nothing, and neither does closing one of the two.
	herOther := open(t, server, hafsa)
	his.expectNoPresence(t)
	hers.conn.Close()
	his.expectNoPresence(t)
	a.expectPresence(t, ali, id, "online")

	// The time is from when she left, not from when she came.
	a.exec(t, "UPDATE candidates SET last_seen_at = now() - interval '1 hour' WHERE first_name = 'Hafsa'")
	herOther.conn.Close()
	his.expectPresence(t, id, "last seen")
	a.expectPresence(t, ali, id, "last seen")
}

// A request that opens no live connection is not "online".
func TestAFailedLiveConnectionIsNotOnline(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	his := open(t, a.serve(t), ali)
	expect(t, a.send("GET", liveURL, hafsa, ""), http.StatusBadRequest, unreadableBody)
	his.expectNoPresence(t)
	a.expectPresence(t, ali, id, "never seen")
}

// AC-2 (AC-CHT-007)
func TestOnlyConnectedPeopleSeePresence(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	with := a.connect(t, ali, hafsa, "Hafsa")
	server := a.serve(t)
	his, stranger := open(t, server, ali), open(t, server, bilal)
	hers := open(t, server, hafsa)
	his.expectPresence(t, with.ChatID, "online")

	a.end(t, hafsa, with)
	a.expectPresence(t, ali, with.ChatID, "hidden")
	a.expectPresence(t, hafsa, with.ChatID, "hidden")
	hers.conn.Close()
	his.expectNoPresence(t)
	a.expectPresence(t, ali, with.ChatID, "hidden")
	stranger.expectNoPresence(t)
}

// AC-3 (AC-CHT-006)
func TestTheSwitchHidesOnlineLastSeenAndTyping(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his := open(t, server, ali)
	hers := open(t, server, hafsa)
	his.expectPresence(t, id, "online")

	// His app hears it at once, or it would go on showing "online".
	a.switchChat(t, hafsa, true, false)
	his.expectPresence(t, id, "hidden")
	a.expectPresence(t, ali, id, "hidden")
	a.expectPresence(t, hafsa, id, "online") // she still sees his
	hers.typeInVain(t, id)
	his.expectNoEvent(t)
	his.typeIn(t, id)
	hers.expectEvent(t, typingEvent(id, "null"))

	// Nothing shows that she comes, goes or changes the other switch.
	a.switchChat(t, hafsa, false, false)
	hers.conn.Close()
	his.expectNoPresence(t)
	a.expectPresence(t, ali, id, "hidden")
	hers = open(t, server, hafsa)
	his.expectNoPresence(t)

	a.switchChat(t, hafsa, false, true)
	his.expectPresence(t, id, "online")
	a.expectPresence(t, ali, id, "online")
	hers.typeIn(t, id)
	his.expectEvent(t, typingEvent(id, "null"))
}

// AC-4, AC-5 (FR-CHT-043) and AC-6
func TestTypingNamesTheRepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	usman := a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	server := a.serve(t)
	hers, herWali := open(t, server, hafsa), open(t, server, usman)
	brother := open(t, server, farhan)

	// Only Farhan is there, so Ali is not online. Farhan sees that Hafsa is.
	hers.expectNoPresence(t)
	a.expectPresence(t, hafsa, id, "never seen")
	a.expectPresence(t, farhan, id, "online")

	// Ali's switch is only about Ali.
	a.switchChat(t, ali, true, false)
	brother.typeIn(t, id)
	for _, p := range []*phone{hers, herWali} {
		p.expectEvent(t, typingEvent(id, `{"name":"Farhan","relationship":"brother"}`))
	}
	a.switchChat(t, ali, true, true)
	hers.expectPresence(t, id, "hidden")
	hers.expectPresence(t, id, "never seen")

	his := open(t, server, ali)
	hers.expectPresence(t, id, "online")
	his.typeIn(t, id)
	hers.expectEvent(t, typingEvent(id, "null"))
	brother.expectNoEvent(t) // without a name he would think that Hafsa types
}

// AC-8
func TestTypingOfSomeoneWhoMayNotWriteIsIgnored(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	with := a.connect(t, ali, hafsa, "Hafsa")
	id := with.ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	usman := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	sana := a.represent(t, "Sana", "Ali", "assistant", "browse") // can't read the chat
	server := a.serve(t)
	hers, his, brother := open(t, server, hafsa), open(t, server, ali), open(t, server, farhan)
	wali, assistant, stranger := open(t, server, usman), open(t, server, sana), open(t, server, bilal)

	for _, p := range []*phone{wali, assistant, stranger} {
		p.typeInVain(t, id)
	}
	hers.expectNoEvent(t)

	a.exec(t, "UPDATE representatives SET verification_status = 'expired' WHERE first_name = 'Farhan'")
	brother.typeInVain(t, id)
	hers.expectNoEvent(t)
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")
	his.typeInVain(t, id)
	brother.typeInVain(t, id)
	hers.expectNoEvent(t)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")

	// Every phone still works, and they may write again.
	his.typeIn(t, id)
	hers.expectEvent(t, typingEvent(id, "null"))
	brother.typeIn(t, id)
	hers.expectEvent(t, typingEvent(id, `{"name":"Farhan","relationship":"brother"}`))

	expect(t, a.send("DELETE", a.linkURL(t, "Farhan"), ali, ""), http.StatusNoContent, "")
	hers.expectEvent(t, chatChanged(id)) // he no longer reads along (M6-09)
	brother.typeInVain(t, id)
	hers.expectNoEvent(t)
	a.end(t, ali, with)
	hers.expectEvent(t, `{"chatId":"`+id+`","type":"chat_changed"}`)
	his.typeInVain(t, id)
	hers.expectNoEvent(t)
}

func TestWrongLiveMessagesAreIgnoredButNotTooMany(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)
	for _, text := range []string{
		"", "{", "null", "[]", "5", `{}`, `{"type":"dance","chatId":"` + id + `"}`, `{"type":"typing"}`, `{"type":"typing","chatId":"not-an-id"}`,
	} {
		his.say(t, text)
	}
	his.typeIn(t, id) // the tenth in this second
	hers.expectEvent(t, typingEvent(id, "null"))
	hers.expectNoEvent(t)

	time.Sleep(1100 * time.Millisecond)
	for range 11 {
		his.conn.WriteMessage(websocket.TextMessage, []byte("{}"))
	}
	var reason *websocket.CloseError
	if err := his.expectClosed(t, 2*time.Second); !errors.As(err, &reason) || reason.Code != websocket.ClosePolicyViolation {
		t.Errorf("expected the server to close it, got %v", err)
	}
}
