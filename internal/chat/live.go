package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	writeTimeout = 10 * time.Second // for a phone with a slow network
	maxWaiting   = 100              // events that wait for one phone
)

// Live knows which phones are connected now and sends them events. It is only in the memory
// of this one server. A phone that misses an event finds everything in the database when it
// connects again.
//
// Go idea: many requests use the map at the same moment, and Go crashes when they change it
// together. The mutex lets one in at a time.
type Live struct {
	pool   *pgxpool.Pool
	images storage.Bucket // the chat images
	// Silence is how long a phone may stay silent before it is closed.
	Silence time.Duration
	// Now is the clock for the limits of messages and edits. Tests change it.
	Now func() time.Time

	mu     sync.Mutex
	phones map[pgtype.UUID]map[chan []byte]bool // the open connections of each account
	count  int
}

// NewLive returns a Live without any connected phone.
func NewLive(pool *pgxpool.Pool, images storage.Bucket) *Live {
	return &Live{pool: pool, images: images, Silence: time.Minute, Now: time.Now, phones: map[pgtype.UUID]map[chan []byte]bool{}}
}

// upgrader turns a request into a WebSocket: a connection that stays open, over which the
// server can send something at any time.
var upgrader = websocket.Upgrader{
	// This check protects logins in cookies from other websites. Ours is in a header, which
	// another website can't send.
	CheckOrigin: func(*http.Request) bool { return true },
	Error: func(w http.ResponseWriter, _ *http.Request, status int, reason error) {
		if status == http.StatusInternalServerError {
			httpx.WriteServerError(w, "live connection not opened", reason)
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "The request could not be read.")
	},
}

// Open answers GET /api/v1/live, and keeps running until the connection closes. That is at
// the latest when the access token expires.
func (l *Live) Open(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID, expiresAt time.Time) {
	// Before the phone hears that it is connected, so it can't miss an event in between.
	events, isFirst := l.add(accountID)
	defer l.remove(accountID, events)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // upgrader.Error has answered
	}
	defer conn.Close()
	go func() {
		defer conn.Close() // this also ends the loop below
		l.write(conn, events, expiresAt)
	}()

	l.saveLastSeen(r.Context(), accountID)
	if isFirst {
		l.tellPresence(r.Context(), accountID, false)
	}
	defer func() {
		l.remove(accountID, events)
		if !l.isOnline(accountID) { // otherwise another phone is still there
			l.saveLastSeen(r.Context(), accountID)
			l.tellPresence(r.Context(), accountID, false)
		}
	}()

	// A phone answers each ping with a pong by itself. Reading also shows that a phone is gone.
	conn.SetReadLimit(1024)
	stillThere := func(string) error { return conn.SetReadDeadline(time.Now().Add(l.Silence)) }
	conn.SetPongHandler(stillThere)
	stillThere("")
	var limit messageLimit
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if limit.exceeded(time.Now()) {
			reason := websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Too many messages.")
			conn.WriteControl(websocket.CloseMessage, reason, time.Now().Add(writeTimeout))
			return
		}
		l.received(r.Context(), accountID, data)
	}
}

// write sends the events to one phone, and a ping to check that it is still there.
func (l *Live) write(conn *websocket.Conn, events <-chan []byte, expiresAt time.Time) {
	ping := time.NewTicker(l.Silence / 2)
	defer ping.Stop()
	expired := time.After(time.Until(expiresAt))
	// Go idea: select waits for whichever of these channels has something first.
	for {
		var err error
		select {
		case event, open := <-events:
			if !open {
				return
			}
			conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			err = conn.WriteMessage(websocket.TextMessage, event)
		case <-ping.C:
			err = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout))
		case <-expired:
			reason := websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "The access token expired.")
			conn.WriteControl(websocket.CloseMessage, reason, time.Now().Add(writeTimeout))
			return
		}
		if err != nil {
			return
		}
	}
}

// add starts to collect the events for one phone. isFirst is true if the account had no other.
func (l *Live) add(accountID pgtype.UUID) (events chan []byte, isFirst bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	events = make(chan []byte, maxWaiting)
	isFirst = len(l.phones[accountID]) == 0
	if l.phones[accountID] == nil {
		l.phones[accountID] = map[chan []byte]bool{}
	}
	l.phones[accountID][events] = true
	l.count++
	slog.Info("live connections", "count", l.count)
	return events, isFirst
}

// remove forgets a phone. It does nothing if that happened already.
func (l *Live) remove(accountID pgtype.UUID, events chan []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(accountID, events)
}

// drop is remove for a caller that has locked the mutex.
func (l *Live) drop(accountID pgtype.UUID, events chan []byte) {
	if !l.phones[accountID][events] {
		return
	}
	close(events) // ends write
	delete(l.phones[accountID], events)
	if len(l.phones[accountID]) == 0 {
		delete(l.phones, accountID)
	}
	l.count--
	slog.Info("live connections", "count", l.count)
}

// send gives an event to every phone of an account. It never waits: a phone that is too slow
// is closed, and loads everything again when it comes back. It returns false if no phone is there.
func (l *Live) send(accountID pgtype.UUID, event []byte) (sent bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for events := range l.phones[accountID] {
		select {
		case events <- event:
			sent = true
		default: // no room left
			l.drop(accountID, events)
		}
	}
	return sent
}

// messageSent sends a new message to everyone in its chat, also to the other phones of the
// sender. It is delivered to whoever of the other side is connected now. Those of the other side
// who are not are returned. The side of the sender gets this type of event: an image that waited
// is not new for them. An image that is not delivered goes only to that side.
func (l *Live) messageSent(ctx context.Context, message db.Message, about details, ownEvent string) (missed []member) {
	reached, notReached := l.tell(ctx, message.ChatID, func(reader member) map[string]any {
		eventType := ownEvent
		if reader.candidateID != message.CandidateID {
			if !about.hasArrived(message.ID) {
				return nil
			}
			eventType = "message"
		}
		return map[string]any{"type": eventType, "message": messageFor(reader, message, about)}
	})
	for _, reader := range reached {
		if reader.candidateID != message.CandidateID {
			l.loaded(ctx, reader, []pgtype.UUID{message.ChatID}, message.Position.Int64)
		}
	}
	for _, reader := range notReached {
		if reader.candidateID != message.CandidateID {
			missed = append(missed, reader)
		}
	}
	return missed
}

// ChatChanged tells both people that the chat between them opened or ended.
func (l *Live) ChatChanged(ctx context.Context, oneID, otherID pgtype.UUID) {
	chatID, err := db.New(l.pool).FindChat(context.WithoutCancel(ctx), db.FindChatParams{OneID: oneID, OtherID: otherID})
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return
	}
	l.tell(ctx, chatID, func(member) map[string]any { return map[string]any{"type": "chat_changed"} })
}

// ReadersChanged tells the other side of each chat of this candidate that other people read along
// from now on (M6-09). Also in an ended chat, because it can still be read.
func (l *Live) ReadersChanged(ctx context.Context, accountID pgtype.UUID) {
	ctx = context.WithoutCancel(ctx) // the others also hear it when the request breaks off now
	chats, err := db.New(l.pool).ListOwnChats(ctx, accountID)
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return
	}
	for _, chat := range chats {
		l.tell(ctx, chat.ChatID, func(reader member) map[string]any {
			if reader.candidateID == chat.CandidateID {
				return nil
			}
			return map[string]any{"type": "chat_changed"}
		})
	}
}

// tell sends an event to everyone who may read this chat now. It returns those with a connected
// phone, and those without one. eventFor makes it for one of them, or returns nil for
// nothing. An error is only logged: what happened is saved, and the apps load it later.
func (l *Live) tell(ctx context.Context, chatID pgtype.UUID, eventFor func(reader member) map[string]any) (reached, missed []member) {
	// Without the cancel, the others also get it when the sender's own request breaks off now.
	readers, err := db.New(l.pool).ListChatAccounts(context.WithoutCancel(ctx), chatID)
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return nil, nil
	}
	for _, row := range readers {
		reader := member{candidateID: row.CandidateID, accountID: row.AccountID, isCandidate: row.IsCandidate, maySend: row.MaySend}
		event := eventFor(reader)
		if event == nil {
			continue
		}
		event["chatId"] = chatID
		data, err := json.Marshal(event)
		if err != nil {
			slog.Error("live event not sent", "error", err)
			return reached, missed
		}
		if l.send(reader.accountID, data) {
			reached = append(reached, reader)
		} else {
			missed = append(missed, reader)
		}
	}
	return reached, missed
}
