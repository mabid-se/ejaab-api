package chat

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// SetArchived answers PUT and DELETE /api/v1/chats/{id}/archive: this account puts a chat away in
// its own inbox, or takes it out again. Nobody else is told.
func SetArchived(pool *pgxpool.Pool, archived bool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, pool, accountID)
		if !ok {
			return
		}
		queries := db.New(pool)
		id, _, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		var err error
		if archived {
			err = queries.ArchiveChat(r.Context(), db.ArchiveChatParams{ChatID: id, AccountID: accountID})
		} else {
			err = queries.UnarchiveChat(r.Context(), db.UnarchiveChatParams{ChatID: id, AccountID: accountID})
		}
		if err != nil {
			httpx.WriteServerError(w, "archive of chats not changed", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
