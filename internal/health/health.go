// Package health tells us whether the server and its database work.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// Ready answers GET /health/ready: 200 if the database answers, 503 if not.
//
// Go idea: a pool is a set of open database connections that requests share.
// Ready takes the pool and returns the handler, so the handler can use it.
func Ready(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Go idea: a context carries a time limit. The query stops after 3
		// seconds, so a silent database can't keep the caller waiting.
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		// Ping is written by sqlc from health.sql.
		if _, err := db.New(pool).Ping(ctx); err != nil {
			slog.Error("database not ready", "error", err)
			httpx.WriteError(w, http.StatusServiceUnavailable, "Service unavailable. Please try again.")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}
