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

// GetNotificationSettings answers GET /api/v1/account/notifications.
func GetNotificationSettings(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		settings, err := db.New(pool).GetNotificationSettings(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "notification settings not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{
			"messages": settings.NotifyMessages, "invitations": settings.NotifyInvitations, "reminders": settings.NotifyReminders,
		})
	}
}

// SetNotificationSettings answers PUT /api/v1/account/notifications. The package notify checks
// the answers before it sends anything.
func SetNotificationSettings(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			Messages, Invitations, Reminders *bool // nil when left out, so none is switched by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		missing := ""
		switch {
		case body.Messages == nil:
			missing = "messages"
		case body.Invitations == nil:
			missing = "invitations"
		case body.Reminders == nil:
			missing = "reminders"
		}
		if missing != "" {
			httpx.WriteFieldError(w, missing, "Please choose on or off.")
			return
		}
		changed, err := db.New(pool).SaveNotificationSettings(r.Context(), db.SaveNotificationSettingsParams{
			ID: accountID, NotifyMessages: *body.Messages, NotifyInvitations: *body.Invitations, NotifyReminders: *body.Reminders,
		})
		if err != nil {
			httpx.WriteServerError(w, "notification settings not saved", err)
			return
		}
		if changed == 0 { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
