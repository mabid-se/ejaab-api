package chat

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// How long a message can be edited (DEC-074).
const (
	editTime       = 3 * time.Hour    // after sending
	editTimeOpened = 15 * time.Minute // after the other candidate opened it, within the 3 hours
)

// editableUntil returns until when this member can edit a message, or false if they can't now.
// Only the account that sent it can, and not after it changed to the other side. When one of the
// two switched read receipts off, the time must not show if the message was opened. So it is
// then always the short one. An image can't be edited.
func editableUntil(me member, one db.Message, about details) (time.Time, bool) {
	sentAt := one.CreatedAt.Time
	until := sentAt.Add(editTime)
	if !about.receipts.ShowsRead.Bool {
		until = sentAt.Add(editTimeOpened)
	} else if opened := one.OpenedAt.Time.Add(editTimeOpened); one.OpenedAt.Valid && opened.Before(until) {
		until = opened
	}
	return until, one.Text.Valid && isSender(me, one) && about.canWrite && about.now.Before(until)
}

func isSender(me member, one db.Message) bool {
	return one.AccountID == me.accountID && one.CandidateID == me.candidateID
}

// Edit answers PATCH /api/v1/chats/{id}/messages/{messageId}. The earlier text is kept, and
// nobody is notified.
func Edit(live *Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, chatID, otherID, ok := readWriter(w, r, live.pool, accountID)
		if !ok {
			return
		}
		message, ok := findMessage(w, r, db.New(live.pool), me, chatID, r.PathValue("messageId"))
		if !ok {
			return
		}
		if !isSender(me, message) {
			httpx.WriteError(w, http.StatusNotFound, "Message not found.")
			return
		}
		var body struct{ Text string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		text, ok := checkText(w, body.Text)
		if !ok {
			return
		}
		edited, about, isChanged, err := live.edit(r.Context(), me, otherID, message, text)
		if err != nil {
			writeSaveError(w, err)
			return
		}
		if isChanged {
			live.tell(r.Context(), chatID, func(reader member) map[string]any {
				return map[string]any{"type": "message_changed", "message": messageFor(reader, edited, about)}
			})
		}
		httpx.WriteJSON(w, http.StatusOK, messageFor(me, edited, about))
	}
}

// edit gives a message a new text. isChanged is false if it has this text already, also when the
// app tries again because it got no answer.
func (l *Live) edit(ctx context.Context, me member, otherID pgtype.UUID, message db.Message, text string) (edited db.Message, about details, isChanged bool, err error) {
	err = pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		if err := queries.LockChatToSend(ctx, message.ChatID); err != nil {
			return err
		}
		// Again, because it can have changed before the lock.
		if edited, err = queries.GetMessage(ctx, message.ID); err != nil {
			return err
		}
		if about, err = l.readDetails(ctx, queries, me, message.ChatID, otherID, message.ID); err != nil {
			return err
		}
		if edited.Text.String == text {
			return nil
		}
		if err := checkOpen(about.status); err != nil { // readWriter has checked the rest
			return err
		}
		if _, ok := editableUntil(me, edited, about); !ok {
			return errTooLate
		}
		if err := checkLimits(ctx, queries, me.accountID, about.now); err != nil {
			return err
		}
		if err := queries.SaveVersion(ctx, message.ID); err != nil {
			return err
		}
		isChanged = true
		edited, err = queries.EditMessage(ctx, db.EditMessageParams{ID: message.ID, Text: text})
		return err
	})
	return edited, about, isChanged, err
}
