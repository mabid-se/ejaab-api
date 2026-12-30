package verification

import (
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// Required lets a request through only if the user is verified and, for a representative,
// the candidate too. It goes between the login check and the endpoint:
//
//	login.ForUser(verification.Required(pool, invitations.Send(pool)))
//
// It reads the database every time, so a new status counts at once. It doesn't check what a
// representative's role allows, or that they have a candidate: the endpoint does that.
func Required(pool *pgxpool.Pool, next func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID)) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		needed, isRepresentative, err := accounts.VerificationNeeded(r.Context(), db.New(pool), accountID)
		switch {
		case errors.Is(err, pgx.ErrNoRows): // the account is deleted
			auth.WriteLogInAgain(w)
		case err != nil:
			httpx.WriteServerError(w, "verification not read", err)
		case len(needed) == 0:
			next(w, r, accountID)
		default:
			WriteNotVerified(w, needed, isRepresentative)
		}
	}
}

// WriteNotVerified says who must verify first. It takes what accounts.VerificationNeeded
// returned.
func WriteNotVerified(w http.ResponseWriter, needed []string, isRepresentative bool) {
	if isRepresentative && !slices.Contains(needed, "representative") { // only the candidate is missing
		httpx.WriteError(w, http.StatusForbidden, "The candidate must verify their identity first.")
		return
	}
	httpx.WriteError(w, http.StatusForbidden, "Please verify your identity first.")
}
