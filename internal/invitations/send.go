// Package invitations lets candidates invite each other. Never log who invited whom.
package invitations

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/settings"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// errNoneLeft means that the candidate has sent all invitations for today.
var errNoneLeft = errors.New("no invitations left today")

// leftToday returns how many invitations the candidate and the representatives can still
// send together today (DEC-055). It is never below 0, also when an admin lowers the limit.
func leftToday(ctx context.Context, database db.DBTX, candidateID pgtype.UUID, now time.Time) (int, error) {
	limit, err := settings.DailyInvitations(ctx, database)
	if err != nil {
		return 0, err
	}
	sent, err := db.New(database).CountInvitationsSince(ctx, db.CountInvitationsSinceParams{
		SenderID: candidateID, Since: pgtype.Timestamptz{Time: matching.DayStartInPakistan(now), Valid: true},
	})
	return max(0, limit-int(sent)), err
}

// Send answers POST /api/v1/invitations (DEC-053). Never log why it was refused, or the note.
func Send(notifier notify.Service, bucket storage.Bucket, now func() time.Time) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// A note that is left out or null becomes "" here.
		var body struct{ CandidateID, Note string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		sender, ok := matching.ReadVerified(w, r, notifier.Pool, accountID, profiles.SendInvitations)
		if !ok {
			return
		}
		note, problem := profiles.CheckNote(body.Note)
		if problem != "" {
			httpx.WriteFieldError(w, "note", problem)
			return
		}
		var recipientID pgtype.UUID
		if recipientID.Scan(body.CandidateID) != nil { // not written like an ID
			matching.WriteNotAvailable(w)
			return
		}
		var recipientAccount pgtype.UUID
		var sent []map[string]any
		err := pgx.BeginFunc(r.Context(), notifier.Pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			// Two invitations between the same people, or from the same candidate, wait for each
			// other. So the second one finds the first, and both count for the daily limit.
			if err := queries.LockPair(r.Context(), []pgtype.UUID{sender.ID, recipientID}); err != nil {
				return err
			}
			var err error
			if recipientAccount, err = matching.CheckInvitation(r.Context(), queries, sender.ID, recipientID); err != nil {
				return err
			}
			left, err := leftToday(r.Context(), tx, sender.ID, now())
			if err != nil {
				return err
			}
			if left == 0 {
				return errNoneLeft
			}
			err = queries.UndoBeforeInviting(r.Context(), db.UndoBeforeInvitingParams{SenderID: sender.ID, RecipientID: recipientID, AccountID: accountID})
			if err != nil {
				return err
			}
			id, err := queries.SendInvitation(r.Context(), db.SendInvitationParams{
				SenderID: sender.ID, RecipientID: recipientID, AccountID: accountID, Note: note,
			})
			if err != nil {
				return err
			}
			// Made before it is saved for good, so an error never hides an invitation that was sent.
			sent, err = readSent(r.Context(), queries, bucket, db.ListSentInvitationsParams{SenderID: sender.ID, ID: id, PageSize: 1})
			return err
		})
		var refused matching.CannotInvite
		switch {
		case errors.Is(err, matching.ErrNotAvailable):
			matching.WriteNotAvailable(w)
		case errors.Is(err, errNoneLeft):
			httpx.WriteError(w, http.StatusTooManyRequests, "You have sent all invitations for today. Please try again tomorrow.")
		case errors.As(err, &refused):
			httpx.WriteError(w, http.StatusConflict, refused.Error())
		case err != nil:
			matching.WriteReadError(w, err)
		default:
			notifier.Send(recipientAccount, notify.InvitationReceived)
			httpx.WriteJSON(w, http.StatusCreated, sent[0])
		}
	}
}
