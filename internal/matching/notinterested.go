package matching

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const notInterestedPageSize = 20

// ListNotInterested answers GET /api/v1/not-interested: the people whom the candidate, or a
// representative for them, marked as "Not interested" (DEC-059).
func ListNotInterested(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.Browse)
		if !ok {
			return
		}
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		queries := db.New(pool)
		total, err := queries.CountNotInterested(r.Context(), candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "not interested list not counted", err)
			return
		}
		marks, err := queries.ListNotInterested(r.Context(), db.ListNotInterestedParams{
			CandidateID: candidate.ID, PageSize: notInterestedPageSize, Skip: (page - 1) * notInterestedPageSize,
		})
		if err != nil {
			httpx.WriteServerError(w, "not interested list not read", err)
			return
		}
		var ids []pgtype.UUID
		for _, mark := range marks {
			ids = append(ids, mark.OtherCandidateID)
		}
		cards, err := readCards(r.Context(), queries, bucket, candidate.ID, ids)
		if err != nil {
			writeReadError(w, err)
			return
		}
		for i, mark := range marks { // the cards have the same order
			cards[i]["markedBy"] = pgtype.Text{String: mark.Representative, Valid: mark.Representative != ""}
			cards[i]["markedAt"] = mark.CreatedAt.Time.UTC()
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": cards, "meta": map[string]int64{"page": page, "pageSize": notInterestedPageSize, "total": total},
		})
	}
}

// MarkNotInterested answers PUT /api/v1/candidates/{id}/not-interested. The other person is
// not told. Never log who marked whom.
func MarkNotInterested(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.Shortlist)
		if !ok {
			return
		}
		queries := db.New(pool)
		id, err := findViewable(r, queries, candidate.ID)
		if errors.Is(err, errNotAvailable) {
			writeNotAvailable(w)
			return
		}
		if err == nil {
			err = queries.MarkNotInterested(r.Context(), db.MarkNotInterestedParams{
				CandidateID: candidate.ID, OtherCandidateID: id, AccountID: accountID,
			})
		}
		if err != nil {
			httpx.WriteServerError(w, "not interested not saved", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// UndoNotInterested answers DELETE /api/v1/candidates/{id}/not-interested. It works the same
// for someone who is not marked, or no longer available.
func UndoNotInterested(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.Shortlist)
		if !ok {
			return
		}
		var id pgtype.UUID
		if id.Scan(r.PathValue("id")) == nil { // otherwise it is not an ID, so nobody has it
			err := db.New(pool).UndoNotInterested(r.Context(), db.UndoNotInterestedParams{CandidateID: candidate.ID, OtherCandidateID: id})
			if err != nil {
				httpx.WriteServerError(w, "not interested not undone", err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
