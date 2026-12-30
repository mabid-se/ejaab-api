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

const (
	selectedPageSize = 20
	maxSelected      = 100
)

// ListSelectedUsers answers GET /api/v1/profile/selected-users. As with the other privacy
// settings, only the candidate may see or change the list.
func ListSelectedUsers(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.OnlyCandidate)
		if !ok {
			return
		}
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		queries := db.New(pool)
		selected, err := queries.ListSelectedUsers(r.Context(), db.ListSelectedUsersParams{
			CandidateID: candidate.ID, PageSize: selectedPageSize, Skip: (page - 1) * selectedPageSize,
		})
		if err != nil {
			httpx.WriteServerError(w, "selected users not read", err)
			return
		}
		cards, err := readCards(r.Context(), queries, bucket, candidate.ID, selected.Ids)
		if err != nil {
			writeReadError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": cards, "meta": map[string]int64{"page": page, "pageSize": selectedPageSize, "total": selected.Total},
		})
	}
}

var errListFull = errors.New("no more people can be selected")

// SelectUser answers PUT /api/v1/profile/selected-users/{id}. Nobody is told about it.
func SelectUser(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		if _, ok := readVerified(w, r, pool, accountID, profiles.OnlyCandidate); !ok {
			return
		}
		// ChangeProfile locks the candidate, so two requests can't both take the last place.
		err := profiles.ChangeProfile(r.Context(), pool, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			queries := db.New(tx)
			id, err := findViewable(r, queries, candidate.ID)
			if err != nil {
				return err
			}
			others, err := queries.CountOtherSelectedUsers(ctx, db.CountOtherSelectedUsersParams{CandidateID: candidate.ID, SelectedID: id})
			if err != nil {
				return err
			}
			if others >= maxSelected {
				return errListFull
			}
			return queries.SelectUser(ctx, db.SelectUserParams{CandidateID: candidate.ID, SelectedID: id})
		})
		switch {
		case errors.Is(err, errNotAvailable):
			writeNotAvailable(w)
		case errors.Is(err, errListFull):
			httpx.WriteError(w, http.StatusConflict, "You can select up to 100 people. Please remove one first.")
		case err != nil:
			profiles.WriteChangeError(w, r, pool, accountID, err)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// UnselectUser answers DELETE /api/v1/profile/selected-users/{id}. It works the same for
// someone who is not on the list, or no longer available.
func UnselectUser(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.OnlyCandidate)
		if !ok {
			return
		}
		var id pgtype.UUID
		if id.Scan(r.PathValue("id")) == nil { // otherwise it is not an ID, so nobody has it
			if err := db.New(pool).UnselectUser(r.Context(), db.UnselectUserParams{CandidateID: candidate.ID, SelectedID: id}); err != nil {
				httpx.WriteServerError(w, "selected user not removed", err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
