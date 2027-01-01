package notify

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const (
	delivered = `{"status":"ok","id":"fake-receipt"}`
	phoneGone = `{"status":"error","message":"\"ExponentPushToken[fake-1]\" is not a registered push notification recipient","details":{"error":"DeviceNotRegistered"}}`
)

// hafsaWithPhones saves Hafsa with this many phones: fake-1, fake-2 and so on.
func hafsaWithPhones(t *testing.T, phones int) (*pgxpool.Pool, pgtype.UUID) {
	t.Helper()
	pool := testdb.New(t)
	var id pgtype.UUID
	if err := pool.QueryRow(t.Context(), "INSERT INTO accounts (email) VALUES ('hafsa@example.com') RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	// The newest phone is asked for first, so fake-1 is the newest.
	_, err := pool.Exec(t.Context(), `WITH logins AS (
			INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
			SELECT $1, n::text::bytea, now() + interval '1 day' FROM generate_series(1, $2::int) n
			RETURNING id, refresh_token_hash)
		INSERT INTO push_tokens (token, session_id, created_at)
		SELECT 'ExponentPushToken[fake-' || n || ']', id, now() - n * interval '1 minute'
		FROM logins, LATERAL (SELECT convert_from(refresh_token_hash, 'UTF8')::int AS n) number`, id, phones)
	if err != nil {
		t.Fatal(err)
	}
	return pool, id
}

// fakeServer answers every request in the same way and passes the requests on.
func fakeServer(t *testing.T, status int, answer string) (url string, requests chan string) {
	t.Helper()
	requests = make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		// Before the answer, so that it is there when SendNow returns.
		requests <- r.Method + " " + r.Header.Get("Content-Type") + " " + string(body)
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	return server.URL, requests
}

// next waits for something that happens in the background.
func next(t *testing.T, what string, from chan string) string {
	t.Helper()
	select {
	case got := <-from:
		return got
	case <-time.After(10 * time.Second):
		t.Fatalf("expected %s, got nothing", what)
		return ""
	}
}

// logLines passes on every line of the log.
type logLines chan string

func (l logLines) Write(line []byte) (int, error) {
	l <- string(line)
	return len(line), nil
}

// captureLog is only for tests without t.Parallel, because all tests share the log.
func captureLog(t *testing.T) logLines {
	lines := make(logLines, 10)
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(lines, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return lines
}

func expectNothingPrivate(t *testing.T, text string) {
	t.Helper()
	for _, private := range []string{"hafsa", "ExponentPushToken", "fake-1"} {
		if strings.Contains(text, private) {
			t.Errorf("%q must not be in the log: %s", private, text)
		}
	}
}

func TestEveryNotificationHasAFixedGeneralText(t *testing.T) {
	t.Parallel()
	pool, hafsa := hafsaWithPhones(t, 1)
	url, requests := fakeServer(t, 200, `{"data":[`+delivered+`]}`)

	for kind, c := range map[string]struct {
		notification Notification
		text         string
	}{
		"profile_changed":        {ProfileChanged, "There is an update to your profile."},
		"representative_waiting": {RepresentativeWaiting, "Someone is waiting for your confirmation."},
		"access_changed":         {AccessChanged, "Your access to a profile has changed."},
		"consent_reminder":       {ConsentReminder, "A profile you manage is still waiting for the candidate."},
		"document_expiry":        {DocumentExpiry, "Please check your ID document in Ejaab."},
		"review_updated":         {ReviewUpdated, "There is news about your Ejaab review."},
		"invitation_received":    {InvitationReceived, "You have a new invitation."},
		"invitation_accepted":    {InvitationAccepted, "An invitation was accepted."},
		"message_received":       {MessageReceived, "You have a new message."},
		"invitation_reminder":    {InvitationReminder, "An invitation is waiting for your answer."},
	} {
		Service{Pool: pool, ExpoURL: url}.Send(hafsa, c.notification)

		want := `POST application/json [{"body":"` + c.text + `","data":{"type":"` + kind + `"},"to":"ExponentPushToken[fake-1]"}]`
		if got := next(t, "a notification", requests); got != want {
			t.Errorf("expected %s, got %s", want, got)
		}
	}
}

func TestWithoutAPhoneTheSameTextIsEmailed(t *testing.T) {
	t.Parallel()
	pool, hafsa := hafsaWithPhones(t, 0)
	url, emails := fakeServer(t, 200, `{}`)

	Service{Pool: pool, Email: Resend{URL: url}}.Send(hafsa, ProfileChanged)

	var email struct {
		To            []string
		Subject, Text string
	}
	_, body, _ := strings.Cut(next(t, "an email", emails), "application/json ")
	if err := json.Unmarshal([]byte(body), &email); err != nil {
		t.Fatal(err)
	}
	if len(email.To) != 1 || email.To[0] != "hafsa@example.com" || email.Text != "There is an update to your profile." || email.Subject != "You have a message on Ejaab" {
		t.Errorf("wrong email: %+v", email)
	}
}

func TestAPhoneThatExpoNoLongerKnowsIsForgotten(t *testing.T) {
	pool, hafsa := hafsaWithPhones(t, 2)
	logs := captureLog(t)
	url, requests := fakeServer(t, 200, `{"data":[`+phoneGone+`,`+delivered+`]}`)

	// SendNow, because the phone is only deleted after the log line.
	if err := (Service{Pool: pool, ExpoURL: url}).SendNow(hafsa, ProfileChanged); err != nil {
		t.Fatal(err)
	}

	next(t, "a notification", requests)
	line := next(t, "a log line", logs)
	if !strings.Contains(line, "DeviceNotRegistered") || !strings.Contains(line, "profile_changed") {
		t.Errorf("expected Expo's code and the type in the log, got %s", line)
	}
	expectNothingPrivate(t, line)

	Service{Pool: pool, ExpoURL: url}.Send(hafsa, ProfileChanged)
	if got := next(t, "a notification", requests); strings.Contains(got, "fake-1") || !strings.Contains(got, "fake-2") {
		t.Errorf("expected only the second phone, got %s", got)
	}
}

func TestWhenExpoKnowsNoneOfThePhonesAnEmailIsSent(t *testing.T) {
	t.Parallel()
	pool, hafsa := hafsaWithPhones(t, 1)
	expo, _ := fakeServer(t, 200, `{"data":[`+phoneGone+`]}`)
	resend, emails := fakeServer(t, 200, `{}`)

	Service{Pool: pool, ExpoURL: expo, Email: Resend{URL: resend}}.Send(hafsa, ProfileChanged)

	next(t, "an email", emails)
}

func TestAFailedNotificationIsOnlyLogged(t *testing.T) {
	refusal, _ := fakeServer(t, 400, `{"errors":[{"code":"PUSH_TOO_MANY_EXPERIENCE_IDS","message":"ExponentPushToken[fake-1]"}]}`)
	brokenTicket, _ := fakeServer(t, 200, `{"data":[{"status":"error","message":"ExponentPushToken[fake-1]","details":{"error":"MessageRateExceeded"}}]}`)
	noTickets, _ := fakeServer(t, 200, `{}`)
	pool, hafsa := hafsaWithPhones(t, 1)
	noPhones, sameHafsa := hafsaWithPhones(t, 0)
	const nobody = "http://127.0.0.1:1" // nothing listens on port 1

	for _, c := range []struct {
		name, expo string
		pool       *pgxpool.Pool
		hafsa      pgtype.UUID
		reason     string
	}{
		{"Expo is down", nobody, pool, hafsa, "refused"},
		{"Expo refuses the request", refusal, pool, hafsa, "PUSH_TOO_MANY_EXPERIENCE_IDS"},
		{"Expo refuses the phone", brokenTicket, pool, hafsa, "MessageRateExceeded"},
		{"Expo gives a strange answer", noTickets, pool, hafsa, "0 answers"},
		{"the email service is down", nobody, noPhones, sameHafsa, "refused"},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs := captureLog(t)

			Service{Pool: c.pool, ExpoURL: c.expo, Email: Resend{URL: nobody}}.Send(c.hafsa, ProfileChanged)

			line := next(t, "a log line", logs)
			if !strings.Contains(line, c.reason) || !strings.Contains(line, "profile_changed") {
				t.Errorf("expected %q and the type in the log, got %s", c.reason, line)
			}
			expectNothingPrivate(t, line)
		})
	}
}

func TestTheCallerDoesNotWaitForExpo(t *testing.T) {
	pool, hafsa := hafsaWithPhones(t, 1)
	logs := captureLog(t)
	asked, answer := make(chan string, 1), make(chan bool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- "asked"
		<-answer // Expo is silent until the test lets it go
	}))
	defer server.Close()

	Service{Pool: pool, ExpoURL: server.URL}.Send(hafsa, ProfileChanged)

	// Send has already returned here, while Expo has not answered yet.
	next(t, "a request to Expo", asked)
	close(answer)
	next(t, "a log line", logs)
}
