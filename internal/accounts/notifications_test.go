package accounts

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/notify"
)

const switchesURL = "/api/v1/account/notifications"

func switches(messages, invitations, reminders string) string {
	return `{"invitations":` + invitations + `,"messages":` + messages + `,"reminders":` + reminders + `}`
}

// AC-6 to AC-8
func TestEachUserChoosesTheirOwnNotifications(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, farhan := a.signUp(t, "hafsa@example.com"), a.signUp(t, "farhan@example.com")
	expect(t, a.send("GET", switchesURL, hafsa, ""), http.StatusOK, switches("true", "true", "true"))

	// Each switch alone, so none is mixed up with another.
	for _, choice := range []string{
		switches("true", "false", "false"), switches("false", "true", "false"), switches("false", "false", "true"),
		switches("false", "false", "false"),
	} {
		expect(t, a.send("PUT", switchesURL, hafsa, choice), http.StatusNoContent, "")
		expect(t, a.send("GET", switchesURL, hafsa, ""), http.StatusOK, choice)
	}
	expect(t, a.send("GET", switchesURL, farhan, ""), http.StatusOK, switches("true", "true", "true"))

	for _, email := range []string{"hafsa@example.com", "farhan@example.com"} {
		var id pgtype.UUID
		if err := a.pool.QueryRow(t.Context(), "SELECT id FROM accounts WHERE email = $1", email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		a.notifier.Send(id, notify.MessageReceived)
		a.notifier.Send(id, notify.ReviewUpdated)
	}
	a.notices.Expect(t, "hafsa@example.com: There is news about your Ejaab review.",
		"farhan@example.com: There is news about your Ejaab review.", "farhan@example.com: You have a new message.")
}

func TestNotificationSettingsThatAreRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	for field, body := range map[string]string{
		"messages":    `{"invitations":false,"reminders":false}`,
		"invitations": `{"messages":false,"reminders":false}`,
		"reminders":   `{"messages":false,"invitations":false,"reminders":null}`,
	} {
		expect(t, a.send("PUT", switchesURL, hafsa, body), http.StatusBadRequest,
			`{"errors":[{"field":"`+field+`","message":"Please choose on or off."}],"message":"Please check the details you entered.","statusCode":400}`)
	}
	expect(t, a.send("GET", switchesURL, hafsa, ""), http.StatusOK, switches("true", "true", "true"))

	a.exec(t, "UPDATE accounts SET deleted_at = now()")
	for _, token := range []string{"", hafsa} {
		expect(t, a.send("GET", switchesURL, token, ""), http.StatusUnauthorized, logInAgain)
		expect(t, a.send("PUT", switchesURL, token, switches("true", "true", "true")), http.StatusUnauthorized, logInAgain)
	}
}
