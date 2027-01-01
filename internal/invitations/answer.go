package invitations

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

var (
	errNoInvitation = errors.New("the candidate has no such invitation")
	errAnswered     = errors.New("the invitation is not pending")
)

// Accept answers POST /api/v1/invitations/{id}/accept: the two people are connected at once
// (DEC-046). Never log who accepted whom.
func Accept(notifier notify.Service, bucket storage.Bucket, live *chat.Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readRecipient(w, r, notifier.Pool, accountID)
		if !ok {
			return
		}
		var accepted []map[string]any
		var toTell []pgtype.UUID
		var otherID pgtype.UUID
		err := change(r, notifier.Pool, candidate.ID, accountID, "accepted", func(ctx context.Context, queries *db.Queries, invitationID, senderID pgtype.UUID) error {
			otherID = senderID
			// The last choice counts, so accepting undoes "Not interested".
			err := queries.UndoNotInterested(ctx, db.UndoNotInterestedParams{CandidateID: candidate.ID, OtherCandidateID: senderID})
			if err != nil {
				return err
			}
			connectionID, err := queries.Connect(ctx, invitationID)
			if err != nil {
				return err
			}
			if err := queries.OpenChat(ctx, db.OpenChatParams{OneID: candidate.ID, OtherID: senderID}); err != nil {
				return err
			}
			if toTell, err = queries.ListAccountsToTell(ctx, invitationID); err != nil {
				return err
			}
			// Made before it is saved for good, as in Send.
			accepted, err = readConnections(ctx, queries, bucket, db.ListConnectionsParams{CandidateID: candidate.ID, ID: connectionID, PageSize: 1})
			return err
		})
		if err != nil {
			writeAnswerError(w, err)
			return
		}
		live.ChatChanged(r.Context(), candidate.ID, otherID)
		for _, account := range toTell {
			notifier.Send(account, notify.InvitationAccepted)
		}
		httpx.WriteJSON(w, http.StatusOK, accepted[0])
	}
}

// Reject answers POST /api/v1/invitations/{id}/reject. The sender is not told, and no longer
// finds this candidate (DEC-015). Never log it.
func Reject(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readRecipient(w, r, pool, accountID)
		if !ok {
			return
		}
		err := change(r, pool, candidate.ID, accountID, "rejected", func(ctx context.Context, queries *db.Queries, _, senderID pgtype.UUID) error {
			return queries.SaveRelationshipEvent(ctx, db.SaveRelationshipEventParams{
				CandidateID: candidate.ID, OtherCandidateID: senderID, Kind: "rejected", AccountID: accountID,
			})
		})
		if err != nil {
			writeAnswerError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// Withdraw answers POST /api/v1/invitations/{id}/withdraw, for the side that sent it.
func Withdraw(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := matching.ReadVerified(w, r, pool, accountID, profiles.SendInvitations)
		if !ok {
			return
		}
		if err := change(r, pool, candidate.ID, accountID, "withdrawn", nil); err != nil {
			writeAnswerError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// readRecipient reads the verified candidate who answers an invitation. A representative is
// told that only the candidate can. Otherwise it sends the error and returns false.
func readRecipient(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) (db.Candidate, bool) {
	candidate, err := profiles.ReadCandidate(r.Context(), pool, accountID, profiles.OnlyCandidate)
	if errors.Is(err, profiles.ErrOnlyCandidate) {
		httpx.WriteError(w, http.StatusForbidden, "Only the candidate can answer an invitation.")
		return candidate, false
	}
	// It reads the candidate again, so it also answers for any other error.
	return matching.ReadVerified(w, r, pool, accountID, profiles.OnlyCandidate)
}

// change gives the invitation in the address its new status, if it is pending. The candidate
// must be who sent it to withdraw it, and who received it for the rest. also does what
// belongs to it in the same transaction, and can be nil.
func change(r *http.Request, pool *pgxpool.Pool, candidateID, accountID pgtype.UUID, status string,
	also func(ctx context.Context, queries *db.Queries, invitationID, otherID pgtype.UUID) error,
) error {
	ctx := r.Context()
	var id pgtype.UUID
	if id.Scan(r.PathValue("id")) != nil { // not written like an ID
		return errNoInvitation
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		invitation, err := queries.GetInvitation(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoInvitation
		}
		if err != nil {
			return err
		}
		mine, other := invitation.RecipientID, invitation.SenderID
		if status == "withdrawn" {
			mine, other = other, mine
		}
		if mine != candidateID {
			return errNoInvitation
		}
		// Whatever happens between these two people waits for each other, as in Send.
		if err := queries.LockPair(ctx, []pgtype.UUID{mine, other}); err != nil {
			return err
		}
		// Before the status: that must not tell more about someone who is not available.
		viewable, err := queries.IsViewable(ctx, db.IsViewableParams{ViewerID: mine, CandidateID: other})
		if err != nil {
			return err
		}
		if !viewable {
			return matching.ErrNotAvailable
		}
		changed, err := queries.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: id, Status: status, AccountID: accountID})
		if err != nil {
			return err
		}
		if changed == 0 {
			return errAnswered
		}
		if also == nil {
			return nil
		}
		return also(ctx, queries, id, other)
	})
}

func writeAnswerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoInvitation):
		httpx.WriteError(w, http.StatusNotFound, "Invitation not found.")
	case errors.Is(err, matching.ErrNotAvailable):
		matching.WriteNotAvailable(w)
	case errors.Is(err, errAnswered):
		httpx.WriteError(w, http.StatusConflict, "This invitation can no longer be changed.")
	default:
		matching.WriteReadError(w, err)
	}
}
