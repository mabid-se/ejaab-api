package chat_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const liveURL = "/api/v1/live"

// phone is one live connection of a user.
type phone struct {
	conn     *websocket.Conn
	events   chan string // each event as JSON. It is closed with the connection
	presence chan string // the presence events, apart, because every opened phone sends them
	closed   chan error  // why it was closed
	pongs    chan bool   // the answers of the server to a ping
}

// serve starts a real server, because a live connection needs a real network.
func (a *app) serve(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(a.handler)
	t.Cleanup(server.Close)
	return server
}

// open connects a phone, and reads its events in the background.
func open(t *testing.T, server *httptest.Server, token string) *phone {
	t.Helper()
	address := "ws" + strings.TrimPrefix(server.URL, "http") + liveURL
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), address, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	p := &phone{conn: conn, events: make(chan string, 100), presence: make(chan string, 100), closed: make(chan error, 1), pongs: make(chan bool, 100)}
	conn.SetPongHandler(func(string) error {
		p.pongs <- true
		return nil
	})
	go func() {
		defer close(p.events)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				p.closed <- err
				return
			}
			if bytes.Contains(data, []byte(`"type":"presence"`)) {
				p.presence <- string(data)
				continue
			}
			p.events <- string(bytes.TrimSpace(data))
		}
	}()
	return p
}

// expectEvent waits for one event, within the 2 seconds of NFR-002.
func (p *phone) expectEvent(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-p.events:
		if got != want {
			t.Errorf("expected the event %s, got %s", want, got)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("expected the event %s, got none", want)
	}
}

func (p *phone) expectNoEvent(t *testing.T) {
	t.Helper()
	select {
	case got := <-p.events:
		t.Errorf("expected no event, got %s", got)
	case <-time.After(300 * time.Millisecond):
	}
}

func (p *phone) expectClosed(t *testing.T, within time.Duration) error {
	t.Helper()
	select {
	case err := <-p.closed:
		return err
	case <-time.After(within):
		t.Fatal("expected the connection to close")
		return nil
	}
}

// event is a "message" event with this answer of the API, which a candidate got for an own
// message. mine is true for the candidate's other phones, and false for the other side.
func event(t *testing.T, chatID string, sent message, mine bool) string {
	t.Helper()
	sent.Mine, sent.SentByMe, sent.Receipt = mine, mine, nil
	if mine {
		sent.Receipt = new("sent") // it is sent to the phones before it can be delivered
	}
	return messageEvent(t, chatID, sent)
}

// messageEvent is the "message" event with this message.
func messageEvent(t *testing.T, chatID string, one message) string {
	t.Helper()
	return eventOf(t, "message", chatID, one)
}

// eventOf is an event of this type with exactly this message. Only the sender learns until when
// it can be edited.
func eventOf(t *testing.T, eventType, chatID string, one message) string {
	t.Helper()
	if !one.SentByMe {
		one.EditableUntil = nil
	}
	var text any = one.Text
	if one.Image != nil {
		text = nil
	}
	data, err := json.Marshal(map[string]any{"type": eventType, "chatId": chatID, "message": map[string]any{
		"id": one.ID, "mine": one.Mine, "sentByMe": one.SentByMe, "sentBy": one.SentBy, "text": text, "image": one.Image, "sentAt": one.SentAt,
		"receipt": one.Receipt, "edited": one.Edited, "editableUntil": one.EditableUntil,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// AC-2 (NFR-002) and AC-9
func TestAMessageArrivesAtOnceOnEveryPhone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	hers, herOther, his, stranger := open(t, server, hafsa), open(t, server, hafsa), open(t, server, ali), open(t, server, bilal)

	sent := a.writeWell(t, ali, id, 1, "Salam")
	hers.expectEvent(t, event(t, id, sent, false))
	herOther.expectEvent(t, event(t, id, sent, false))
	his.expectEvent(t, event(t, id, sent, true))
	his.expectEvent(t, receiptsEvent(id, 1, "delivered"))

	// A second try of the app saves nothing, so it sends nothing.
	a.write(ali, id, messageID(1), "Salam")
	hers.expectNoEvent(t)

	// One phone closes, and the other one goes on.
	hers.conn.Close()
	sent = a.writeWell(t, ali, id, 2, "Are you there?")
	herOther.expectEvent(t, event(t, id, sent, false))
	stranger.expectNoEvent(t)
}

// AC-1, AC-6 and AC-7, live
func TestBothHearThatTheirChatChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)
	with := a.connect(t, ali, hafsa, "Hafsa")
	changed := `{"chatId":"` + with.ChatID + `","type":"chat_changed"}`
	his.expectEvent(t, changed)
	hers.expectEvent(t, changed)
	a.end(t, hafsa, with)
	his.expectEvent(t, changed)
	hers.expectEvent(t, changed)

	// Nothing changes now, and an event would tell him about the block.
	a.end(t, hafsa, with)
	expect(t, a.send("PUT", "/api/v1/candidates/"+a.id(t, "Ali")+"/block", hafsa, ""), http.StatusNoContent, "")
	his.expectNoEvent(t)
}

// AC-6, live: a block that ends the connection
func TestBothHearThatABlockEndedTheChat(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	his := open(t, a.serve(t), ali)
	expect(t, a.send("PUT", "/api/v1/candidates/"+a.id(t, "Ali")+"/block", hafsa, ""), http.StatusNoContent, "")
	his.expectEvent(t, `{"chatId":"`+with.ChatID+`","type":"chat_changed"}`)
}

// AC-10
func TestTheLiveConnectionClosesWithTheLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	hers := open(t, server, a.token(t, "Hafsa", 2*time.Second))
	// Go idea: CloseError is what the other side says when it closes properly.
	var reason *websocket.CloseError
	if err := hers.expectClosed(t, 5*time.Second); !errors.As(err, &reason) || reason.Code != websocket.ClosePolicyViolation {
		t.Errorf("expected the server to close it, got %v", err)
	}
	a.writeWell(t, ali, id, 1, "Salam")
	a.expectMessages(t, hafsa, id, "Salam") // nothing is lost
	again := open(t, server, hafsa)
	again.expectNoEvent(t) // the app loads it, as above
	sent := a.writeWell(t, ali, id, 2, "Salam again")
	again.expectEvent(t, event(t, id, sent, false))
}

// AC-10
func TestAPhoneThatStopsAnsweringIsClosed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.live.Silence = time.Second
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)
	his.conn.SetPingHandler(func(string) error { return nil }) // his phone no longer answers
	his.expectClosed(t, 5*time.Second)
	time.Sleep(time.Second)
	sent := a.writeWell(t, ali, id, 1, "Salam") // hers answers, so it is still open
	hers.expectEvent(t, event(t, id, sent, false))
}

// AC-9
func TestTheLiveConnectionNeedsALogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	expect(t, a.send("GET", liveURL, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("GET", liveURL, a.candidate(t, "Ali", "male"), ""), http.StatusBadRequest, unreadableBody)
}
