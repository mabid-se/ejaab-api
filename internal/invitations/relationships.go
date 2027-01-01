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
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// The two ways to keep one person away, as in the table relationship_events. A block works
// both ways. Whoever hides from someone still finds them (DEC-016).
const (
	Blocked    = "blocked"
	HiddenFrom = "hidden_from"
)

var (
	errNoConnection = errors.New("the candidate has no such connection")
	errConnected    = errors.New("the two are connected")
)

// EndConnection answers POST /api/v1/connections/{id}/end. The other person is not told, and
// no longer finds this candidate (DEC-057). Never log who left whom.
func EndConnection(pool *pgxpool.Pool, live *chat.Live) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readOnlyCandidate(w, r, pool, accountID)
		if !ok {
			return
		}
		ctx := r.Context()
		var other pgtype.UUID
		var ended bool
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			var id pgtype.UUID
			if id.Scan(r.PathValue("id")) != nil { // not written like an ID
				return errNoConnection
			}
			connection, err := queries.GetConnection(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return errNoConnection
			}
			if err != nil {
				return err
			}
			other = connection.SenderID
			switch candidate.ID {
			case connection.SenderID:
				other = connection.RecipientID
			case connection.RecipientID:
			default:
				return errNoConnection
			}
			if err := queries.LockPair(ctx, []pgtype.UUID{candidate.ID, other}); err != nil {
				return err
			}
			ended, err = endConnection(ctx, queries, db.EndConnectionParams{
				ID: id, CandidateID: candidate.ID, OtherCandidateID: other, AccountID: accountID,
			})
			return err
		})
		switch {
		case errors.Is(err, errNoConnection):
			httpx.WriteError(w, http.StatusNotFound, "Connection not found.")
		case err != nil:
			httpx.WriteServerError(w, "connection not ended", err)
		default:
			if ended {
				live.ChatChanged(ctx, candidate.ID, other)
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// endConnection ends a connection, and says if there was an open one. A message that is being
// sent waits, so none is saved after the end.
func endConnection(ctx context.Context, queries *db.Queries, which db.EndConnectionParams) (bool, error) {
	err := queries.LockChat(ctx, db.LockChatParams{OneID: which.CandidateID, OtherID: which.OtherCandidateID})
	if err != nil {
		return false, err
	}
	ended, err := queries.EndConnection(ctx, which)
	return ended > 0, err
}

// Exclude answers PUT /api/v1/candidates/{id}/block and /hide. The other person is not told.
// Never log who blocked or hid from whom.
func Exclude(pool *pgxpool.Pool, live *chat.Live, kind string) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readOnlyCandidate(w, r, pool, accountID)
		if !ok {
			return
		}
		var other pgtype.UUID
		if other.Scan(r.PathValue("id")) != nil { // not written like an ID
			matching.WriteNotAvailable(w)
			return
		}
		var ended bool
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) (err error) {
			ended, err = exclude(r.Context(), db.New(tx), db.SaveRelationshipEventParams{
				CandidateID: candidate.ID, OtherCandidateID: other, Kind: kind, AccountID: accountID,
			})
			return err
		})
		switch {
		case errors.Is(err, matching.ErrNotAvailable):
			matching.WriteNotAvailable(w)
		case errors.Is(err, errConnected):
			httpx.WriteError(w, http.StatusConflict, "You are connected. Please end the connection first.")
		case err != nil:
			httpx.WriteServerError(w, "block or hide not saved", err)
		default:
			if ended { // otherwise a live event would tell the other person about the block
				live.ChatChanged(r.Context(), candidate.ID, other)
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// exclude saves a block or a hide, and ends what there still is between the two people.
// It says if that was an open connection.
func exclude(ctx context.Context, queries *db.Queries, event db.SaveRelationshipEventParams) (ended bool, err error) {
	me, other := event.CandidateID, event.OtherCandidateID
	// An invitation or an accept at the same moment waits, so a blocked person is never connected.
	if err := queries.LockPair(ctx, []pgtype.UUID{me, other}); err != nil {
		return false, err
	}
	allowed, err := queries.MayExclude(ctx, db.MayExcludeParams{CandidateID: me, OtherCandidateID: other, Kind: event.Kind})
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, matching.ErrNotAvailable
	}
	if event.Kind == HiddenFrom {
		connected, err := queries.IsConnected(ctx, db.IsConnectedParams{OneID: me, OtherID: other})
		if err != nil {
			return false, err
		}
		if connected {
			return false, errConnected
		}
	}
	// Without an ID, this ends the open connection between the two, if there is one.
	ended, err = endConnection(ctx, queries, db.EndConnectionParams{CandidateID: me, OtherCandidateID: other, AccountID: event.AccountID})
	if err != nil {
		return false, err
	}
	if err := answerPending(ctx, queries, event); err != nil {
		return false, err
	}
	return ended, queries.SaveRelationshipEvent(ctx, event)
}

// answerPending rejects a pending invitation from the person in event, or withdraws the one
// to them.
func answerPending(ctx context.Context, queries *db.Queries, event db.SaveRelationshipEventParams) error {
	pending, err := queries.GetPendingInvitation(ctx, db.GetPendingInvitationParams{OneID: event.CandidateID, OtherID: event.OtherCandidateID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	status := "withdrawn"
	if pending.SenderID == event.OtherCandidateID {
		status = "rejected"
		event.Kind = "rejected" // event is a copy, so the caller still has the block or the hide
		if err := queries.SaveRelationshipEvent(ctx, event); err != nil {
			return err
		}
	}
	_, err = queries.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: pending.ID, Status: status, AccountID: event.AccountID})
	return err
}

// UndoExclude answers DELETE /api/v1/candidates/{id}/block and /hide. It works the same when
// there is nothing to undo. An ended connection or a rejection stays.
func UndoExclude(pool *pgxpool.Pool, kind string) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readOnlyCandidate(w, r, pool, accountID)
		if !ok {
			return
		}
		var other pgtype.UUID
		if other.Scan(r.PathValue("id")) == nil { // otherwise it is not an ID, so nobody has it
			err := db.New(pool).UndoRelationshipEvent(r.Context(), db.UndoRelationshipEventParams{
				CandidateID: candidate.ID, OtherCandidateID: other, Kind: kind, AccountID: accountID,
			})
			if err != nil {
				httpx.WriteServerError(w, "block or hide not undone", err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ListExcluded answers GET /api/v1/blocked and /api/v1/hidden-from.
func ListExcluded(pool *pgxpool.Pool, kind string) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readOnlyCandidate(w, r, pool, accountID)
		if !ok {
			return
		}
		writePage(w, r, pool, pageSize, candidate.ID, func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error) {
			total, err := queries.CountExcludedPeople(ctx, db.CountExcludedPeopleParams{CandidateID: candidateID, Kind: kind})
			if err != nil {
				return nil, 0, err
			}
			rows, err := queries.ListExcludedPeople(ctx, db.ListExcludedPeopleParams{CandidateID: candidateID, Kind: kind, PageSize: pageSize, Skip: skip})
			people := []map[string]any{} // not nil, so the apps never receive null
			for _, row := range rows {
				people = append(people, map[string]any{
					"id": row.OtherCandidateID, "firstName": row.FirstName, "at": row.CreatedAt.Time.UTC(),
				})
			}
			return map[string]any{"data": people}, total, err
		})
	}
}

// readOnlyCandidate reads the candidate for what no representative may do. Unlike
// matching.ReadVerified, it also works without verification: safety must not depend on a
// valid ID. Otherwise it sends the error and returns false.
func readOnlyCandidate(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) (db.Candidate, bool) {
	candidate, err := profiles.ReadCandidate(r.Context(), pool, accountID, profiles.OnlyCandidate)
	if err != nil {
		profiles.WriteChangeError(w, r, pool, accountID, err)
	}
	return candidate, err == nil
}
