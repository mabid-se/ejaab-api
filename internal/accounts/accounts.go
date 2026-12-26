// Package accounts holds what a logged-in user can read and change about their
// own account.
package accounts

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// Get answers GET /api/v1/account.
func Get(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		accountType, err := db.New(pool).GetAccountType(r.Context(), accountID)
		// An access token still works for up to 15 minutes after its account is
		// deleted, so a missing account is an ordinary case, not a server error.
		if errors.Is(err, pgx.ErrNoRows) {
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "account not read", err)
			return
		}
		// pgtype.Text is a text that can be empty in the database. It becomes
		// null in the JSON when it is.
		httpx.WriteJSON(w, http.StatusOK, map[string]pgtype.Text{"type": accountType})
	}
}

// SetType answers PUT /api/v1/account/type.
func SetType(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Type string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Type != "candidate" && body.Type != "representative" {
			httpx.WriteFieldError(w, "type", "Please choose candidate or representative.")
			return
		}
		changed, err := db.New(pool).SetAccountType(r.Context(), db.SetAccountTypeParams{
			ID: accountID, Type: pgtype.Text{String: body.Type, Valid: true},
		})
		if err != nil {
			httpx.WriteServerError(w, "account type not saved", err)
			return
		}
		if changed == 0 {
			auth.WriteLogInAgain(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
