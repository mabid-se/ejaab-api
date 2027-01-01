package chat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

const (
	messagesPageSize = 50
	maxCharacters    = 2000 // the database has the same limit

	// For each account, in all its chats together (M6-05).
	maxInAMinute = 30
	maxInADay    = 1000
)

var (
	errEnded   = errors.New("the two are not connected, or the other is deleted")
	errPaused  = errors.New("the other is not available now")
	errTooLate = errors.New("the time to edit the message is over")
	errUsedID  = errors.New("the ID belongs to another message")
	errTooFast = errors.New("too many messages in a minute")
	errTooMany = errors.New("too many messages in 24 hours")

	errTooManyImages = errors.New("too many images in 24 hours")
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

// details is what messageFor needs to know besides the message.
type details struct {
	wrote    senders
	pictures map[pgtype.UUID]picture
	receipts db.ChatReceipt // of the side that sees the message
	status   string         // of the chat, for the member who sees it. readChats leaves it empty
	canWrite bool           // the member who sees it may write in this chat now
	now      time.Time
}

// hasArrived says if the other side gets this message: every text, and an image that was delivered.
func (d details) hasArrived(messageID pgtype.UUID) bool {
	image, isImage := d.pictures[messageID]
	return !isImage || image.Status == imageDelivered
}

// readDetails reads the details of messages in the chat with this other person, for
// the side of this member.
func (l *Live) readDetails(ctx context.Context, queries *db.Queries, me member, chatID, otherID pgtype.UUID, messageIDs ...pgtype.UUID) (details, error) {
	about := details{now: l.Now()}
	other, err := queries.GetOtherState(ctx, db.GetOtherStateParams{CandidateID: me.candidateID, OtherID: otherID})
	if err != nil {
		return about, err
	}
	about.status = statusOf(other)
	about.canWrite = about.status == statusOpen && me.canWrite()
	if about.wrote, err = readSenders(ctx, queries, messageIDs...); err != nil {
		return about, err
	}
	if about.pictures, err = l.readPictures(ctx, queries, messageIDs...); err != nil {
		return about, err
	}
	about.receipts, err = queries.GetChatReceipts(ctx, db.GetChatReceiptsParams{ChatID: chatID, CandidateID: me.candidateID})
	return about, err
}

// messageFor returns a message as this member sees it, with the receipts of their side. The
// other side gets only the first name of a representative: the candidate may hide the surname,
// and it is often the same.
func messageFor(me member, one db.Message, about details) map[string]any {
	mine := one.CandidateID == me.candidateID
	var receipt any // also null for the messages of the other side
	switch {
	case mine && !about.hasArrived(one.ID): // also when later messages have arrived
		receipt = "sent"
	case mine:
		receipt = receiptFor(one, about.receipts)
	}
	var image any // null for a text
	if shown, found := about.pictures[one.ID]; found {
		image = shown
	}
	var sentBy any // stays null in the JSON for the candidate
	if sender, found := about.wrote[one.ID]; found {
		name := sender.FirstName
		if mine && sender.LastName.Valid {
			name += " " + sender.LastName.String
		}
		sentBy = map[string]string{"name": name, "relationship": sender.Relationship}
	}
	var editable any // null when this member can't edit it
	if until, ok := editableUntil(me, one, about); ok {
		editable = until.UTC()
	}
	return map[string]any{
		"id": one.ID, "mine": mine, "sentByMe": one.AccountID == me.accountID, "sentBy": sentBy,
		"text": one.Text, "image": image, "sentAt": one.CreatedAt.Time.UTC(), "receipt": receipt,
		"edited": one.Edited, "editableUntil": editable,
	}
}

// ListMessages answers GET /api/v1/chats/{id}/messages.
func ListMessages(live *Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, live.pool, accountID)
		if !ok {
			return
		}
		queries := db.New(live.pool)
		id, otherID, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		which := db.ListMessagesParams{ChatID: id, CandidateID: me.candidateID, PageSize: messagesPageSize}
		if before := r.URL.Query().Get("before"); before != "" {
			message, ok := findMessage(w, r, queries, me, id, before)
			if !ok {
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
		about, err := live.readDetails(r.Context(), queries, me, id, otherID, ids...)
		if err != nil {
			matching.WriteReadError(w, err) // it also knows when there is no link to an image
			return
		}
		messages := []map[string]any{} // not nil, so the apps never receive null
		for _, row := range rows {
			messages = append(messages, messageFor(me, row, about))
		}
		if len(rows) > 0 {
			live.loaded(r.Context(), me, []pgtype.UUID{id}, rows[0].Position.Int64) // the newest one
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": messages})
	}
}

// findMessage returns the message of this chat with the ID that the app sent. If there is none
// that this member may see, it sends the error and returns false.
func findMessage(w http.ResponseWriter, r *http.Request, queries *db.Queries, me member, chatID pgtype.UUID, text string) (message db.Message, ok bool) {
	var id pgtype.UUID
	err := id.Scan(text)
	if err != nil { // not written like an ID, so no message has it
		err = pgx.ErrNoRows
	} else {
		message, err = queries.FindMessage(r.Context(), db.FindMessageParams{ID: id, ChatID: chatID, CandidateID: me.candidateID})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "Message not found.")
		return message, false
	}
	if err != nil {
		httpx.WriteServerError(w, "message not read", err)
		return message, false
	}
	return message, true
}

// readWriter reads who this user is and the chat in the address, as readMember and findChat do. It
// also refuses whoever may not write.
func readWriter(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) (me member, chatID, otherID pgtype.UUID, ok bool) {
	me, ok = readMember(w, r, pool, accountID)
	if !ok {
		return me, chatID, otherID, false
	}
	if !me.maySend {
		httpx.WriteError(w, http.StatusForbidden, "You do not have permission to do this.")
		return me, chatID, otherID, false
	}
	if len(me.needed) > 0 { // only a candidate: readMember has checked a representative
		verification.WriteNotVerified(w, me.needed, false)
		return me, chatID, otherID, false
	}
	chatID, otherID, ok = findChat(w, r, db.New(pool), me)
	return me, chatID, otherID, ok
}

// checkText returns the text of a message without extra spaces. If it can't be sent, it sends
// the error and returns false.
func checkText(w http.ResponseWriter, text string) (string, bool) {
	text = profiles.CleanText(text)
	if text == "" || utf8.RuneCountInString(text) > maxCharacters {
		httpx.WriteFieldError(w, "text", "Please write a message of up to 2,000 characters.")
		return "", false
	}
	if profiles.HasLink(text) {
		httpx.WriteFieldError(w, "text", "Please remove the link. Links are not allowed in chats.")
		return "", false
	}
	return text, true
}

// checkOpen returns an error if nobody can write in a chat with this status.
func checkOpen(status string) error {
	switch status {
	case statusOpen:
		return nil
	case statusPaused:
		return errPaused
	}
	return errEnded
}

// writeSaveError sends the error of a message that was not saved or not edited.
func writeSaveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUsedID):
		httpx.WriteFieldError(w, "id", "Please send the message again.")
	case errors.Is(err, errEnded):
		httpx.WriteError(w, http.StatusConflict, "This chat has ended.")
	case errors.Is(err, errPaused):
		httpx.WriteError(w, http.StatusConflict, "This member is temporarily unavailable.")
	case errors.Is(err, errTooLate):
		httpx.WriteError(w, http.StatusConflict, "This message can no longer be edited.")
	case errors.Is(err, errTooFast):
		httpx.WriteError(w, http.StatusTooManyRequests, "You are sending messages too fast. Please wait a moment.")
	case errors.Is(err, errTooMany):
		httpx.WriteError(w, http.StatusTooManyRequests, "You have sent too many messages today. Please try again later.")
	case errors.Is(err, errTooManyImages):
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many images today. Please try again tomorrow.")
	case errors.Is(err, matching.ErrNoLink):
		profiles.WriteStorageError(w, "link to a chat image not made", err)
	default:
		httpx.WriteServerError(w, "message not saved", err)
	}
}

// Send answers POST /api/v1/chats/{id}/messages. The message is saved first, and then sent to
// the phones that are connected. Whoever has no connected phone is notified. The sender
// comes from the login, so nobody can write in the name of someone else.
func Send(live *Live, notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, chatID, otherID, ok := readWriter(w, r, live.pool, accountID)
		if !ok {
			return
		}
		var body struct{ ID, Text string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		text, ok := checkText(w, body.Text)
		if !ok {
			return
		}
		var id pgtype.UUID
		if id.Scan(body.ID) != nil { // not written like an ID
			writeSaveError(w, errUsedID)
			return
		}
		live.answerSaved(w, r, notifier, me, otherID, db.SaveMessageParams{
			ID: id, ChatID: chatID, CandidateID: me.candidateID, AccountID: accountID, Text: pgtype.Text{String: text, Valid: true},
		}, nil)
	}
}

// answerSaved saves a message, sends it to the others, and answers the request. The image is nil
// for a text, and for an image that was saved before. isNew is false if nothing was saved now.
func (l *Live) answerSaved(w http.ResponseWriter, r *http.Request, notifier notify.Service, me member, otherID pgtype.UUID, message db.SaveMessageParams, image *newImage) (isNew bool) {
	saved, about, isNew, err := l.save(r.Context(), me, otherID, message, image)
	if err != nil {
		writeSaveError(w, err)
		return false
	}
	status := http.StatusOK
	if isNew {
		status = http.StatusCreated
		notifyMissed(r.Context(), notifier, saved.ChatID, l.messageSent(r.Context(), saved, about, "message"))
	}
	// After sending it live, because this answer can arrive later than the receipts event.
	about.receipts, err = db.New(l.pool).GetChatReceipts(r.Context(), db.GetChatReceiptsParams{ChatID: saved.ChatID, CandidateID: me.candidateID})
	if err != nil { // the app tries again, and the message is not saved twice
		httpx.WriteServerError(w, "receipts not read", err)
		return isNew
	}
	httpx.WriteJSON(w, status, messageFor(me, saved, about))
	return isNew
}

// notifyMissed notifies the people without a connected phone of a new message: the candidate, and
// each representative who may write. Each gets one notification for this chat, and the next one
// only after opening it or after 24 hours.
func notifyMissed(ctx context.Context, notifier notify.Service, chatID pgtype.UUID, missed []member) {
	ctx = context.WithoutCancel(ctx) // the message is saved, also when the sender's request breaks off now
	for _, person := range missed {
		if !person.maySend {
			continue
		}
		isDue, err := db.New(notifier.Pool).SaveNotified(ctx, db.SaveNotifiedParams{ChatID: chatID, AccountID: person.accountID})
		if err != nil { // only logged: the message itself is fine
			slog.Error("notification not sent", "error", err)
			continue
		}
		if isDue > 0 {
			notifier.Send(person.accountID, notify.MessageReceived)
		}
	}
}

// save saves a message once. isNew is false if it was saved before: the app tries again when
// it got no answer. Whoever ends the connection at the same moment waits, or this waits for them.
func (l *Live) save(ctx context.Context, me member, otherID pgtype.UUID, message db.SaveMessageParams, image *newImage) (saved db.Message, about details, isNew bool, err error) {
	err = pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		var isSaved bool
		if saved, isSaved, err = l.findOrCheck(ctx, queries, me, otherID, message); err != nil {
			return err
		}
		if isSaved {
			about, err = l.readDetails(ctx, queries, me, saved.ChatID, otherID, saved.ID)
			return err
		}
		saved, err = queries.SaveMessage(ctx, message)
		if errors.Is(err, pgx.ErrNoRows) { // used in another chat at this moment
			return errUsedID
		}
		if err != nil {
			return err
		}
		if image != nil {
			err := queries.SaveChatImage(ctx, db.SaveChatImageParams{
				MessageID: saved.ID, File: image.file, Status: image.status, SentAt: saved.CreatedAt,
			})
			if err != nil {
				return err
			}
		}
		if image == nil || image.status == imageDelivered { // otherwise the other side must not notice
			if err := queries.UnarchiveForEveryone(ctx, saved.ChatID); err != nil {
				return err
			}
		}
		isNew = true
		// Here, because an error now also undoes the message. Otherwise it could be saved without
		// being sent live.
		about, err = l.readDetails(ctx, queries, me, saved.ChatID, otherID, saved.ID)
		return err
	})
	return saved, about, isNew, err
}

// findOrCheck returns the message if it was saved before. Otherwise it returns an error if this
// member can't send it now. Until the transaction ends, the other messages of the chat wait.
func (l *Live) findOrCheck(ctx context.Context, queries *db.Queries, me member, otherID pgtype.UUID, message db.SaveMessageParams) (saved db.Message, isSaved bool, err error) {
	if err := queries.LockChatToSend(ctx, message.ChatID); err != nil {
		return saved, false, err
	}
	saved, err = queries.GetMessage(ctx, message.ID)
	if err == nil {
		firstText := saved.Text
		if saved.Edited { // since the app sent it for the first time
			if firstText.String, err = queries.GetFirstText(ctx, saved.ID); err != nil {
				return saved, false, err
			}
		}
		if saved.ChatID != message.ChatID || saved.AccountID != message.AccountID || firstText != message.Text {
			return saved, false, errUsedID
		}
		return saved, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return saved, false, err
	}
	other, err := queries.GetOtherState(ctx, db.GetOtherStateParams{CandidateID: me.candidateID, OtherID: otherID})
	if err != nil {
		return saved, false, err
	}
	if err := checkOpen(statusOf(other)); err != nil {
		return saved, false, err
	}
	if err := checkLimits(ctx, queries, message.AccountID, l.Now()); err != nil {
		return saved, false, err
	}
	if !message.Text.Valid { // an image
		return saved, false, checkImageLimit(ctx, queries, message.AccountID, l.Now())
	}
	return saved, false, nil
}

// checkLimits returns an error if this account can't send or edit another message now. Call it in
// the transaction that saves the message, or two at the same moment could pass the limit together.
func checkLimits(ctx context.Context, queries *db.Queries, accountID pgtype.UUID, now time.Time) error {
	if err := queries.LockSender(ctx, accountID); err != nil {
		return err
	}
	sent, err := queries.CountSentMessages(ctx, db.CountSentMessagesParams{
		AccountID: accountID,
		MinuteAgo: pgtype.Timestamptz{Time: now.Add(-time.Minute), Valid: true},
		DayAgo:    pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true},
	})
	switch {
	case err != nil:
		return err
	case sent.SinceDay >= maxInADay:
		return errTooMany
	case sent.SinceMinute >= maxInAMinute:
		return errTooFast
	}
	return nil
}
