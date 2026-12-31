// Package invitations lets candidates invite each other. Never log who invited whom.
package invitations

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// Send answers POST /api/v1/invitations (DEC-053). Never log why it was refused.
func Send(notifier notify.Service, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ CandidateID string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		sender, ok := matching.ReadVerified(w, r, notifier.Pool, accountID, profiles.SendInvitations)
		if !ok {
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
			// Two invitations between the same people wait for each other, so the second one
			// finds the first.
			if err := queries.LockPair(r.Context(), []pgtype.UUID{sender.ID, recipientID}); err != nil {
				return err
			}
			var err error
			if recipientAccount, err = matching.CheckInvitation(r.Context(), queries, sender.ID, recipientID); err != nil {
				return err
			}
			id, err := queries.SendInvitation(r.Context(), db.SendInvitationParams{
				SenderID: sender.ID, RecipientID: recipientID, AccountID: accountID,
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
