package chat

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/imagemodel"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// The number of the image model decides, from 0 (normal) to 1 (explicit) (DEC-206).
const (
	deliveredUnder = 0.2
	rejectedFrom   = 0.9 // between the two, a moderator decides

	maxImagesInADay = 30 // for each account, in all its chats together
)

// The status of an image in the database.
const (
	imageDelivered    = "delivered"
	imageInReview     = "in_review"
	imageRejected     = "rejected"
	imageNotDelivered = "not_delivered" // approved, but the chat was closed by then
)

// ErrAlreadyDecided says that nobody has to decide about this image any more.
var ErrAlreadyDecided = errors.New("the image does not wait for a decision")

// picture is the image of a message for the JSON.
type picture struct {
	URL    *string `json:"url"` // nil becomes null, when nobody may open it
	Status string  `json:"status"`
}

// readPictures returns the image of each of these messages. A text is not in it.
func (l *Live) readPictures(ctx context.Context, queries *db.Queries, messageIDs ...pgtype.UUID) (map[pgtype.UUID]picture, error) {
	rows, err := queries.ListImagesOfMessages(ctx, messageIDs)
	if err != nil {
		return nil, err
	}
	pictures := map[pgtype.UUID]picture{}
	for _, row := range rows {
		if row.Status == imageRejected || row.Status == imageNotDelivered {
			pictures[row.MessageID] = picture{Status: imageRejected} // the same for the sender
			continue
		}
		link, err := l.images.Link(ctx, row.File.String())
		if err != nil {
			return nil, errors.Join(matching.ErrNoLink, err)
		}
		pictures[row.MessageID] = picture{URL: &link, Status: row.Status}
	}
	return pictures, nil
}

// SendImage answers PUT /api/v1/chats/{id}/images/{messageId}. The body is the picture itself. The
// file is stored first, then our own image model checks it, and then the message is saved. So a
// slow model doesn't hold up the chat.
func SendImage(live *Live, notifier notify.Service, modelURL string) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// Reading stops with an error at the limit, so a huge file can't fill the memory.
		sent, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, profiles.MaxPhotoBytes))
		me, chatID, otherID, ok := readWriter(w, r, live.pool, accountID)
		if !ok {
			return
		}
		var id pgtype.UUID
		if id.Scan(r.PathValue("messageId")) != nil { // not written like an ID
			writeSaveError(w, errUsedID)
			return
		}
		message := db.SaveMessageParams{ID: id, ChatID: chatID, CandidateID: me.candidateID, AccountID: accountID} // without a text

		// The rules are checked first, because checking a picture is much more work.
		isSaved := false
		err := pgx.BeginFunc(r.Context(), live.pool, func(tx pgx.Tx) (err error) {
			_, isSaved, err = live.findOrCheck(r.Context(), db.New(tx), me, otherID, message)
			return err
		})
		if err != nil {
			writeSaveError(w, err)
			return
		}
		if isSaved { // the app tries again, because it got no answer
			live.answerSaved(w, r, notifier, me, otherID, message, nil)
			return
		}
		clean, err := profiles.CleanPhoto(sent)
		if readErr != nil || err != nil {
			httpx.WriteFieldError(w, "image", "Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high.")
			return
		}

		// NewV4 is random. The app knows the ID of the message, so that can't be the file's name.
		file := pgtype.UUID{Bytes: uuid.NewV4(), Valid: true}
		if err := live.images.SaveJPEG(r.Context(), file.String(), clean); err != nil {
			live.deleteFile(r.Context(), file) // it may be stored after all
			profiles.WriteStorageError(w, "chat image not stored", err)
			return
		}
		// The file is stored now, so the rest also finishes when the phone hangs up.
		r = r.WithContext(context.WithoutCancel(r.Context()))
		image := &newImage{file: file, status: checkPicture(r.Context(), modelURL, clean)}
		if !live.answerSaved(w, r, notifier, me, otherID, message, image) {
			live.deleteFile(r.Context(), file) // without a row, nothing would ever delete it
		}
	}
}

// newImage is an image that was stored and checked, but is not saved yet.
type newImage struct {
	file   pgtype.UUID
	status string
}

// checkPicture asks the image model what to do with a picture. Without an answer, a moderator
// decides. The model logs why.
func checkPicture(ctx context.Context, modelURL string, jpeg []byte) (status string) {
	number, err := imagemodel.Check(ctx, modelURL, jpeg)
	switch {
	case err != nil:
		return imageInReview
	case number < deliveredUnder:
		return imageDelivered
	case number >= rejectedFrom:
		return imageRejected
	}
	return imageInReview
}

func (l *Live) deleteFile(ctx context.Context, file pgtype.UUID) {
	if err := l.images.Delete(context.WithoutCancel(ctx), file.String()); err != nil {
		slog.Error("file of a refused chat image not deleted", "file", file.String(), "error", err)
	}
}

// checkImageLimit returns an error if this account can't send another image now. checkLimits
// comes first: it makes other messages of the account wait.
func checkImageLimit(ctx context.Context, queries *db.Queries, accountID pgtype.UUID, now time.Time) error {
	sent, err := queries.CountSentImages(ctx, db.CountSentImagesParams{
		AccountID: accountID, Since: pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true},
	})
	if err == nil && sent >= maxImagesInADay {
		return errTooManyImages
	}
	return err
}

// DecideImage saves what a moderator decided about a waiting image. Call it in a transaction, and
// ImageDecided after it. The error is pgx.ErrNoRows if there is no such image.
func DecideImage(ctx context.Context, queries *db.Queries, messageID, adminID pgtype.UUID, approved bool) error {
	chat, err := queries.GetChatOfImage(ctx, messageID)
	if err != nil {
		return err
	}
	// Another decision waits here, and so do new messages and the end of the connection.
	if err := queries.LockChatToSend(ctx, chat.ChatID); err != nil {
		return err
	}
	status, err := queries.GetImageStatus(ctx, messageID)
	if err != nil {
		return err
	}
	if status != imageInReview {
		return ErrAlreadyDecided
	}
	status = imageRejected
	if approved {
		isOpen, err := isOpenForBoth(ctx, queries, chat.CandidateID, chat.OtherCandidateID)
		if err != nil {
			return err
		}
		status = imageNotDelivered
		if isOpen {
			status = imageDelivered
			if err := queries.MoveToEnd(ctx, messageID); err != nil {
				return err
			}
			if err := queries.UnarchiveForEveryone(ctx, chat.ChatID); err != nil {
				return err
			}
		}
	}
	return queries.DecideChatImage(ctx, db.DecideChatImageParams{MessageID: messageID, Status: status, DecidedBy: adminID})
}

// isOpenForBoth says if the chat of these two is open now, as each of them sees it. A chat can be
// paused for only one side: for the one whose partner is not available.
func isOpenForBoth(ctx context.Context, queries *db.Queries, oneID, otherID pgtype.UUID) (bool, error) {
	for _, sides := range []db.GetOtherStateParams{{CandidateID: oneID, OtherID: otherID}, {CandidateID: otherID, OtherID: oneID}} {
		other, err := queries.GetOtherState(ctx, sides)
		if err != nil || statusOf(other) != statusOpen {
			return false, err
		}
	}
	return true, nil
}

// ImageDecided tells the people in the chat what was decided about an image. The side of the
// sender sees the new status, and the other side gets an approved one as a new message. An
// error is only logged: the decision is saved, and the apps load it later.
func (l *Live) ImageDecided(ctx context.Context, notifier notify.Service, messageID pgtype.UUID) {
	ctx = context.WithoutCancel(ctx) // also when the request of the moderator breaks off now
	queries := db.New(l.pool)
	message, err := queries.GetMessage(ctx, messageID)
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return
	}
	chat, err := queries.GetChatOfImage(ctx, messageID)
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return
	}
	sender := member{candidateID: message.CandidateID, accountID: message.AccountID}
	about, err := l.readDetails(ctx, queries, sender, chat.ChatID, chat.OtherCandidateID, messageID)
	if err != nil {
		slog.Error("live event not sent", "error", err)
		return
	}
	notifyMissed(ctx, notifier, chat.ChatID, l.messageSent(ctx, message, about, "message_changed"))
}
