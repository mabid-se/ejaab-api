// Package matching finds candidates for each other.
package matching

import (
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const searchPageSize = 20

// Search answers POST /api/v1/search. It only reads. Never log the filters or the results.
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
		cards, err := readCards(r.Context(), queries, bucket, found.Ids)
		if err != nil {
			writeCardsError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": cards, "meta": map[string]int64{"page": page, "pageSize": searchPageSize, "total": found.Total},
		})
	}
}
