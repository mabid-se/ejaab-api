package auth

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// events returns the events of an account, oldest first, such as "signed_up safety 1".
func (a *app) events(t *testing.T, accountID string) []string {
	t.Helper()
	rows, err := a.pool.Query(t.Context(),
		"SELECT name || ' ' || kind || ' ' || count FROM activity_events WHERE account_id = $1 ORDER BY created_at", accountID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEverySignUpAndLoginIsRecorded(t *testing.T) {
	t.Parallel()
	const address = "hafsa@gmail.com"
	methods := map[string]func(t *testing.T, a *app) string{
		"emailed code": func(t *testing.T, a *app) string {
			a.exec(t, "DELETE FROM login_codes") // so the wait of 60 seconds is over
			return accountIn(t, a.login(t, address, a.requestCode(t, address)).AccessToken)
		},
		"Google": func(t *testing.T, a *app) string { return a.googleLogin(t, gmail("1001", address)) },
		"Apple":  func(t *testing.T, a *app) string { return a.appleLogin(t, appleID("2001", address)) },
	}
	for name, logIn := range methods {
		// Safety events are recorded whatever the answer about analytics is.
		for _, consent := range []string{"NULL", "true", "false"} {
			t.Run(name+", consent "+consent, func(t *testing.T) {
				t.Parallel()
				a := newApp(t)

				id := logIn(t, a)
				a.exec(t, "UPDATE accounts SET analytics_consent = "+consent+
					", analytics_consent_at = CASE WHEN "+consent+" IS NULL THEN NULL ELSE now() END")
				logIn(t, a)
				logIn(t, a)

				want := []string{"signed_up safety 1", "logged_in safety 1", "logged_in safety 1"}
				if got := a.events(t, id); !slices.Equal(got, want) {
					t.Errorf("expected %q, got %q", want, got)
				}
			})
		}
	}
}

func TestALoginIsRecordedWithItsDeviceAndShortenedAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i, method := range []string{"emailed code", "Google"} {
		address := []string{"hafsa@gmail.com", "ali@gmail.com"}[i]
		url, body := googleURL, proofBody(sign(t, a.google.key, gmail("1001", address)))
		if method == "emailed code" {
			url, body = verifyURL, codeBody(address, a.requestCode(t, address))
		}
		req := httptest.NewRequest("POST", url, strings.NewReader(body))
		req.RemoteAddr = "203.0.113.77:5000"
		// A device with a byte that Postgres refuses must not stop the login.
		req.Header.Set("User-Agent", "Ejaab/1.0.0 (Android 15; Pixel 8)\xff")
		rec := httptest.NewRecorder()

		a.handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d %s", method, rec.Code, rec.Body)
		}
		var device, shortIP string
		err := a.pool.QueryRow(t.Context(), `
			SELECT device, short_ip FROM activity_events JOIN accounts ON accounts.id = account_id
			WHERE email = $1`, address).Scan(&device, &shortIP)
		if err != nil {
			t.Fatal(err)
		}
		if device != "Ejaab/1.0.0 (Android 15; Pixel 8)�" || shortIP != "203.0.113.0" {
			t.Errorf("%s: got %q %q", method, device, shortIP)
		}
	}
}

func TestAFailedLoginAndARefreshAreNotRecorded(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	code := a.requestCode(t, "hafsa@example.com")
	a.post(verifyURL, codeBody("hafsa@example.com", wrong(code)))
	got := a.login(t, "hafsa@example.com", code)

	a.refresh(t, got.RefreshToken)

	if events := a.events(t, accountIn(t, got.AccessToken)); len(events) != 1 {
		t.Errorf("expected only the sign-up, got %q", events)
	}
}
