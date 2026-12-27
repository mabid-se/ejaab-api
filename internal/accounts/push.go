package accounts

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// pushTokenFormat is how Expo writes the address of a phone. Expo doesn't say which
// characters can be inside, so every ordinary one is accepted, except [, \ and ].
var pushTokenFormat = regexp.MustCompile(`^ExponentPushToken\[[!-Z^-~]{1,100}\]$`)

// SetPushToken answers PUT /api/v1/push-token. It connects the phone to the login on
// it, so logging out also ends the notifications.
func SetPushToken(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ PushToken, RefreshToken string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if !pushTokenFormat.MatchString(body.PushToken) {
			httpx.WriteFieldError(w, "pushToken", "This phone could not be registered.")
			return
		}
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			sessionID, err := queries.LockSession(r.Context(), db.LockSessionParams{
				RefreshTokenHash: auth.HashToken(body.RefreshToken), AccountID: accountID,
			})
			if err != nil {
				return err
			}
			err = queries.DeleteOldPushToken(r.Context(), db.DeleteOldPushTokenParams{SessionID: sessionID, Token: body.PushToken})
			if err != nil {
				return err
			}
			return queries.SavePushToken(r.Context(), db.SavePushTokenParams{Token: body.PushToken, SessionID: sessionID})
		})
		if errors.Is(err, pgx.ErrNoRows) { // the login has ended, or belongs to someone else
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "phone not registered", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
