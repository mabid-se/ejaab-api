package matching

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const shortlistPageSize = 20

// ListShortlist answers GET /api/v1/shortlist: the people whom the candidate and their
// representatives saved, in one shared list (DEC-046).
func ListShortlist(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := ReadVerified(w, r, pool, accountID, profiles.Browse)
		if !ok {
			return
		}
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		queries := db.New(pool)
		total, err := queries.CountShortlist(r.Context(), candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "shortlist not counted", err)
			return
		}
		entries, err := queries.ListShortlist(r.Context(), db.ListShortlistParams{
			CandidateID: candidate.ID, PageSize: shortlistPageSize, Skip: (page - 1) * shortlistPageSize,
		})
		if err != nil {
			httpx.WriteServerError(w, "shortlist not read", err)
			return
		}
		var ids []pgtype.UUID
		for _, entry := range entries {
			ids = append(ids, entry.ShortlistedID)
		}
		cards, err := ReadCards(r.Context(), queries, bucket, candidate.ID, ids)
		if err != nil {
			WriteReadError(w, err)
			return
		}
		for i, entry := range entries { // the cards have the same order
			cards[i]["addedBy"] = pgtype.Text{String: entry.Representative, Valid: entry.Representative != ""}
			cards[i]["addedAt"] = entry.CreatedAt.Time.UTC()
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": cards, "meta": map[string]int64{"page": page, "pageSize": shortlistPageSize, "total": total},
		})
	}
}

// AddToShortlist answers PUT /api/v1/candidates/{id}/shortlist. This also undoes
// "Not interested". The other person is not told. Never log who saved whom.
func AddToShortlist(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return choose(pool, "shortlist not saved", func(ctx context.Context, queries *db.Queries, candidateID, otherID, accountID pgtype.UUID) error {
		err := queries.UndoNotInterested(ctx, db.UndoNotInterestedParams{CandidateID: candidateID, OtherCandidateID: otherID})
		if err != nil {
			return err
		}
		return queries.AddToShortlist(ctx, db.AddToShortlistParams{CandidateID: candidateID, ShortlistedID: otherID, AccountID: accountID})
	})
}

// choose answers a request that saves someone in the shortlist or marks them as "Not
// interested". Both change two tables, so they happen together or not at all. failure is the
// text for the log.
func choose(pool *pgxpool.Pool, failure string,
	save func(ctx context.Context, queries *db.Queries, candidateID, otherID, accountID pgtype.UUID) error,
) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := ReadVerified(w, r, pool, accountID, profiles.Shortlist)
		if !ok {
			return
		}
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			// Two choices at the same moment wait for each other, so nobody ends in both lists.
			if err := queries.LockViewer(r.Context(), candidate.ID); err != nil {
				return err
			}
			id, err := findViewable(r, queries, candidate.ID)
			if err != nil {
				return err
			}
			return save(r.Context(), queries, candidate.ID, id, accountID)
		})
		switch {
		case errors.Is(err, ErrNotAvailable):
			WriteNotAvailable(w)
		case err != nil:
			httpx.WriteServerError(w, failure, err)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// RemoveFromShortlist answers DELETE /api/v1/candidates/{id}/shortlist. It works the same
// for someone who is not in it, or no longer available.
func RemoveFromShortlist(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := ReadVerified(w, r, pool, accountID, profiles.Shortlist)
		if !ok {
			return
		}
		var id pgtype.UUID
		if id.Scan(r.PathValue("id")) == nil { // otherwise it is not an ID, so nobody has it
			err := db.New(pool).RemoveFromShortlist(r.Context(), db.RemoveFromShortlistParams{CandidateID: candidate.ID, ShortlistedID: id})
			if err != nil {
				httpx.WriteServerError(w, "shortlist entry not removed", err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
