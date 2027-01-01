package chat

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

const (
	messagesPageSize = 50
	maxCharacters    = 2000 // the database has the same limit
)

var (
	errEnded  = errors.New("the two are not connected")
	errUsedID = errors.New("the ID belongs to another message")
)

// senders has the representative who wrote each message. One of the candidate is not in it.
type senders map[pgtype.UUID]db.ListMessageSendersRow

func readSenders(ctx context.Context, queries *db.Queries, messageIDs ...pgtype.UUID) (senders, error) {
	rows, err := queries.ListMessageSenders(ctx, messageIDs)
	wrote := senders{}
	for _, row := range rows {
		wrote[row.ID] = row
	}
	return wrote, err
}

// messageFor returns a message as this account on the side of this candidate sees it. The
// other side gets only the first name of a representative: the candidate may hide the surname,
// and it is often the same.
func messageFor(candidateID, accountID pgtype.UUID, one db.Message, wrote senders) map[string]any {
	mine := one.CandidateID == candidateID
	var sentBy any // stays null in the JSON for the candidate
	if sender, found := wrote[one.ID]; found {
		name := sender.FirstName
		if mine && sender.LastName.Valid {
			name += " " + sender.LastName.String
		}
		sentBy = map[string]string{"name": name, "relationship": sender.Relationship}
	}
	return map[string]any{
		"id": one.ID, "mine": mine, "sentByMe": one.AccountID == accountID, "sentBy": sentBy,
		"text": one.Text, "sentAt": one.CreatedAt.Time.UTC(),
	}
}

// ListMessages answers GET /api/v1/chats/{id}/messages.
func ListMessages(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, pool, accountID)
		if !ok {
			return
		}
		queries := db.New(pool)
		id, _, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		which := db.ListMessagesParams{ChatID: id, PageSize: messagesPageSize}
		if before := r.URL.Query().Get("before"); before != "" {
			var beforeID pgtype.UUID
			var message db.Message
			if beforeID.Scan(before) == nil { // otherwise it is not an ID, so no message has it
				var err error
				message, err = queries.GetMessage(r.Context(), beforeID)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					httpx.WriteServerError(w, "message not read", err)
					return
				}
			}
			if message.ChatID != id { // also when there is no such message
				httpx.WriteError(w, http.StatusNotFound, "Message not found.")
				return
			}
			which.Before = message.Position
		}
		rows, err := queries.ListMessages(r.Context(), which)
		if err != nil {
			httpx.WriteServerError(w, "messages not read", err)
			return
		}
		var ids []pgtype.UUID
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		wrote, err := readSenders(r.Context(), queries, ids...)
		if err != nil {
			httpx.WriteServerError(w, "senders not read", err)
			return
		}
		messages := []map[string]any{} // not nil, so the apps never receive null
		for _, row := range rows {
			messages = append(messages, messageFor(me.candidateID, me.accountID, row, wrote))
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": messages})
	}
}

// Send answers POST /api/v1/chats/{id}/messages. The message is saved first, and then sent to
// the phones that are connected. The sender comes from the login, so nobody can write in the
// name of someone else.
func Send(live *Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, live.pool, accountID)
		if !ok {
			return
		}
		if !me.maySend {
			httpx.WriteError(w, http.StatusForbidden, "You do not have permission to do this.")
			return
		}
		if len(me.needed) > 0 { // only a candidate: readMember has checked a representative
			verification.WriteNotVerified(w, me.needed, false)
			return
		}
		chatID, otherID, ok := findChat(w, r, db.New(live.pool), me)
		if !ok {
			return
		}
		var body struct{ ID, Text string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		text := profiles.CleanText(body.Text)
		if text == "" || utf8.RuneCountInString(text) > maxCharacters {
			httpx.WriteFieldError(w, "text", "Please write a message of up to 2,000 characters.")
			return
		}
		message := db.SaveMessageParams{ChatID: chatID, CandidateID: me.candidateID, AccountID: accountID, Text: text}
		err := errUsedID
		var saved db.Message
		var wrote senders
		var isNew bool
		if message.ID.Scan(body.ID) == nil { // otherwise it is not written like an ID
			saved, wrote, isNew, err = save(r.Context(), live.pool, message, otherID)
		}
		switch {
		case errors.Is(err, errUsedID):
			httpx.WriteFieldError(w, "id", "Please send the message again.")
		case errors.Is(err, errEnded):
			httpx.WriteError(w, http.StatusConflict, "This chat has ended.")
		case err != nil:
			httpx.WriteServerError(w, "message not saved", err)
		case !isNew:
			httpx.WriteJSON(w, http.StatusOK, messageFor(me.candidateID, accountID, saved, wrote))
		default:
			live.messageSent(r.Context(), saved, wrote)
			httpx.WriteJSON(w, http.StatusCreated, messageFor(me.candidateID, accountID, saved, wrote))
		}
	}
}

// save saves a message once. isNew is false if it was saved before: the app tries again when
// it got no answer. Whoever ends the connection at the same moment waits, or this waits for them.
// wrote has the representative, if one wrote it.
func save(ctx context.Context, pool *pgxpool.Pool, message db.SaveMessageParams, otherID pgtype.UUID) (saved db.Message, wrote senders, isNew bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		if err := queries.LockChatToSend(ctx, message.ChatID); err != nil {
			return err
		}
		saved, err = queries.GetMessage(ctx, message.ID)
		if err == nil {
			if saved.ChatID != message.ChatID || saved.AccountID != message.AccountID || saved.Text != message.Text {
				return errUsedID
			}
			wrote, err = readSenders(ctx, queries, saved.ID)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		connected, err := queries.IsConnected(ctx, db.IsConnectedParams{OneID: message.CandidateID, OtherID: otherID})
		if err != nil {
			return err
		}
		if !connected {
			return errEnded
		}
		saved, err = queries.SaveMessage(ctx, message)
		if errors.Is(err, pgx.ErrNoRows) { // used in another chat at this moment
			return errUsedID
		}
		if err != nil {
			return err
		}
		isNew = true
		// Here, because an error now also undoes the message. Otherwise it could be saved without
		// being sent live.
		wrote, err = readSenders(ctx, queries, saved.ID)
		return err
	})
	return saved, wrote, isNew, err
}
