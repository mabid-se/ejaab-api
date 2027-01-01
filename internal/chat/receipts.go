package chat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// receiptFor says how far a side's own message came: to the other candidate's phone, or read by
// them. Their representatives don't count. Without "read", because one of the two switched it
// off, it still says "delivered".
func receiptFor(one db.Message, receipts db.ChatReceipt) string {
	switch {
	case one.OpenedAt.Valid && receipts.ShowsRead.Bool:
		return "read"
	case one.Position.Int64 <= receipts.DeliveredPosition:
		return "delivered"
	}
	return "sent"
}

// Read answers POST /api/v1/chats/{id}/read: this account has read the chat up to this message.
func Read(live *Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, live.pool, accountID)
		if !ok {
			return
		}
		queries := db.New(live.pool)
		chatID, _, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		var body struct{ MessageID string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		message, ok := findMessage(w, r, queries, me, chatID, body.MessageID)
		if !ok {
			return
		}
		if err := live.read(r.Context(), me, chatID, message.Position.Int64); err != nil {
			httpx.WriteServerError(w, "messages not marked as read", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// read saves that this member has read the messages up to this position. It tells the other
// phones of the account, and the other side if the member is the candidate.
func (l *Live) read(ctx context.Context, me member, chatID pgtype.UUID, position int64) error {
	// Also when all of it was read before, or a notification could hold back the next ones.
	if err := db.New(l.pool).ClearNotified(ctx, db.ClearNotifiedParams{ChatID: chatID, AccountID: me.accountID}); err != nil {
		return err
	}
	// What was read has also arrived, even when the app loaded it in a way we didn't see.
	if err := l.delivered(ctx, me, []pgtype.UUID{chatID}, position); err != nil {
		return err
	}
	var newestID pgtype.UUID
	var receipts db.ChatReceipt
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		var err error
		newestID, err = queries.SaveRead(ctx, db.SaveReadParams{
			ChatID: chatID, AccountID: me.accountID, CandidateID: me.candidateID, Position: position,
		})
		if err != nil || !me.isCandidate {
			return err
		}
		err = queries.OpenMessages(ctx, db.OpenMessagesParams{ChatID: chatID, CandidateID: me.candidateID, Position: position})
		if err != nil {
			return err
		}
		receipts, err = queries.GetChatReceipts(ctx, db.GetChatReceiptsParams{ChatID: chatID, CandidateID: me.candidateID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) { // all of it was read before
		return nil
	}
	if err != nil {
		return err
	}
	l.tell(ctx, chatID, func(reader member) map[string]any {
		if reader.accountID != me.accountID {
			return nil
		}
		return map[string]any{"type": "chat_changed"} // the unread number
	})
	if me.isCandidate && receipts.ShowsRead.Bool {
		l.receiptsChanged(ctx, me, chatID, newestID, "read")
	}
	return nil
}

// delivered saves that the messages of these chats up to this position reached a phone of this
// member, and tells the other side if that is the candidate.
func (l *Live) delivered(ctx context.Context, me member, chatIDs []pgtype.UUID, position int64) error {
	// Without the cancel, because the app has the messages also when its request breaks off now.
	rows, err := db.New(l.pool).SaveDelivered(context.WithoutCancel(ctx), db.SaveDeliveredParams{
		ChatIds: chatIDs, AccountID: me.accountID, CandidateID: me.candidateID, Position: position,
	})
	if err != nil || !me.isCandidate {
		return err
	}
	for _, row := range rows {
		l.receiptsChanged(ctx, me, row.ChatID, row.MessageID, "delivered")
	}
	return nil
}

// loaded is delivered for messages that the app asks for. An error is only logged: the app
// still gets its messages, and the next time it loads them this is saved.
func (l *Live) loaded(ctx context.Context, me member, chatIDs []pgtype.UUID, position int64) {
	if err := l.delivered(ctx, me, chatIDs, position); err != nil {
		slog.Error("messages not marked as delivered", "error", err)
	}
}

// receiptsChanged tells everyone on the other side of this member that their messages up to
// this one are now delivered or read.
func (l *Live) receiptsChanged(ctx context.Context, me member, chatID, messageID pgtype.UUID, receipt string) {
	l.tell(ctx, chatID, func(reader member) map[string]any {
		if reader.candidateID == me.candidateID {
			return nil
		}
		return map[string]any{"type": "receipts", "messageId": messageID, "receipt": receipt}
	})
}
