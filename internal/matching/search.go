// Package matching finds candidates for each other.
package matching

import (
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

const searchPageSize = 20

// Search answers POST /api/v1/search. It only reads. Unverified users can search too, but
// they get blurred cards. Never log the filters or the results.
func Search(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		body := struct {
			Filters []filter
			Page    int32 // 32 bits, so that multiplying it below can't become too big
		}{Page: 1} // stays 1 when it is left out
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		queries := db.New(pool)
		searcher, err := profiles.ReadCandidate(r.Context(), pool, accountID, profiles.Browse)
		if err != nil {
			profiles.WriteChangeError(w, r, pool, accountID, err)
			return
		}
		// Read every time, so a new status counts from the next search.
		needed, isRepresentative, err := accounts.VerificationNeeded(r.Context(), queries, accountID)
		if err != nil {
			httpx.WriteServerError(w, "verification not read", err)
			return
		}
		verified := len(needed) == 0
		if body.Page < 1 {
			httpx.WriteFieldError(w, "page", "Please enter a valid page.")
			return
		}
		page := int64(body.Page)
		search := db.SearchCandidatesParams{
			SearcherID: searcher.ID, SearcherGender: searcher.Gender, Today: pgtype.Date{Time: time.Now().UTC(), Valid: true},
			PageSize: searchPageSize, Skip: (page - 1) * searchPageSize,
		}
		used := map[string]bool{}
		for i, f := range body.Filters {
			field, offered := searchFields[f.Field]
			if !offered || used[f.Field] {
				httpx.WriteFieldError(w, fmt.Sprintf("filters[%d].field", i), "Please choose from the options.")
				return
			}
			used[f.Field] = true
			if !verified && !field.unverified {
				verification.WriteNotVerified(w, needed, isRepresentative)
				return
			}
			f.Values, err = profiles.CheckFilter(r.Context(), pool, searcher.Gender, i, f.Field, f.Values, f.Min, f.Max)
			if err != nil {
				profiles.WriteChangeError(w, r, pool, accountID, err)
				return
			}
			field.set(&search, f)
			search.Filtered = append(search.Filtered, field.privacy)
		}
		found, err := queries.SearchCandidates(r.Context(), search)
		if err != nil {
			httpx.WriteServerError(w, "search failed", err)
			return
		}
		var cards []map[string]any
		if verified {
			cards, err = readCards(r.Context(), queries, bucket, searcher.ID, found.Ids)
		} else {
			cards, err = readBlurredCards(r.Context(), queries, found.Ids)
		}
		if err != nil {
			writeReadError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"blurred": !verified, "data": cards, "meta": map[string]int64{"page": page, "pageSize": searchPageSize, "total": found.Total},
		})
	}
}
