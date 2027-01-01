package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// presenceOf is what the other side sees about a candidate who shows it. Online is someone
// with a connected phone.
func (l *Live) presenceOf(accountID pgtype.UUID, lastSeen pgtype.Timestamptz) map[string]any {
	online := l.isOnline(accountID)
	var lastSeenAt any // stays null in the JSON while online, and when never seen
	if !online && lastSeen.Valid {
		lastSeenAt = lastSeen.Time.UTC()
	}
	return map[string]any{"online": online, "lastSeenAt": lastSeenAt}
}

func (l *Live) isOnline(accountID pgtype.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.phones[accountID]) > 0
}

// saveLastSeen saves that the candidate with this account is here now. For a representative it
// does nothing. An error is only logged: the chat works without it.
func (l *Live) saveLastSeen(ctx context.Context, accountID pgtype.UUID) {
	if err := db.New(l.pool).SaveLastSeen(context.WithoutCancel(ctx), accountID); err != nil {
		slog.Error("last seen not saved", "error", err)
	}
}

// PresenceSwitched tells the people who are connected with this candidate that the presence is
// hidden or shown from now on. Otherwise their apps would go on showing "online".
func (l *Live) PresenceSwitched(ctx context.Context, accountID pgtype.UUID) {
	l.tellPresence(ctx, accountID, true)
}

// tellPresence sends the presence of a candidate, as it is now, to the other side of each open
// chat. Whoever hides it sends nothing when they come or go, because even an empty event would
// show that. Only the switch itself sends one.
func (l *Live) tellPresence(ctx context.Context, accountID pgtype.UUID, switched bool) {
	ctx = context.WithoutCancel(ctx) // the others also hear it when the request breaks off now
	chats, err := db.New(l.pool).ListPresenceChats(ctx, accountID)
	if err != nil {
		slog.Error("presence not sent", "error", err)
		return
	}
	for _, chat := range chats {
		if !chat.OnlineStatus && !switched {
			continue
		}
		l.tell(ctx, chat.ChatID, func(reader member) map[string]any {
			if reader.candidateID == chat.CandidateID {
				return nil
			}
			var presence any // null when hidden
			if chat.OnlineStatus {
				presence = l.presenceOf(accountID, chat.LastSeenAt)
			}
			return map[string]any{"type": "presence", "presence": presence}
		})
	}
}

// received handles what an app sends over its live connection. The only thing is that someone
// types. Anything else, also from a newer app, is ignored.
func (l *Live) received(ctx context.Context, accountID pgtype.UUID, data []byte) {
	var event struct{ Type, ChatID string }
	var chatID pgtype.UUID
	if json.Unmarshal(data, &event) != nil || event.Type != "typing" || chatID.Scan(event.ChatID) != nil {
		return
	}
	// Asked each time, because the connection or the permission can end while the phone is there.
	typist, err := db.New(l.pool).GetTypist(ctx, db.GetTypistParams{ChatID: chatID, AccountID: accountID})
	if errors.Is(err, pgx.ErrNoRows) { // they may not write here, or hide their typing
		return
	}
	if err != nil {
		slog.Error("typing not sent", "error", err)
		return
	}
	var sentBy any // null for the candidate, as on a message
	if typist.FirstName.Valid {
		sentBy = map[string]string{"name": typist.FirstName.String, "relationship": typist.Relationship.String}
	}
	l.tell(ctx, chatID, func(reader member) map[string]any {
		// Not to their own side: without a name, a representative would think it is the other person.
		if reader.candidateID == typist.CandidateID {
			return nil
		}
		return map[string]any{"type": "typing", "sentBy": sentBy}
	})
}

// messageLimit notices when a phone sends more than 10 live messages within one second. It
// keeps the times of the last 10.
type messageLimit struct {
	times [10]time.Time
	count int
}

// exceeded counts one more message.
func (m *messageLimit) exceeded(now time.Time) bool {
	oldest := &m.times[m.count%len(m.times)] // the one 10 messages ago, empty at first
	tooMany := now.Sub(*oldest) < time.Second
	*oldest = now
	m.count++
	return tooMany
}
