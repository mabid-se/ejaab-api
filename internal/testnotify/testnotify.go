// Package testnotify stands in for the email service and Expo in tests that send notifications.
// Only tests import it, so it is not part of the built server.
package testnotify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/notify"
)

// Fake keeps the notifications: the emails, and those for a phone.
type Fake struct{ sent chan string }

// New returns the service to give to the handlers, and the fake that receives from it.
func New(t *testing.T, pool *pgxpool.Pool) (notify.Service, Fake) {
	t.Helper()
	fake := Fake{make(chan string, 100)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /expo", func(w http.ResponseWriter, r *http.Request) {
		var messages []struct{ To, Body string }
		if err := json.NewDecoder(r.Body).Decode(&messages); err != nil {
			t.Errorf("wrong Expo request: %v", err)
			return
		}
		var tickets []map[string]string
		for _, message := range messages {
			fake.sent <- message.To + ": " + message.Body
			tickets = append(tickets, map[string]string{"status": "ok"})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": tickets})
	})
	mux.HandleFunc("POST /email", func(w http.ResponseWriter, r *http.Request) {
		var email struct {
			To   []string
			Text string
		}
		if err := json.NewDecoder(r.Body).Decode(&email); err != nil || len(email.To) != 1 {
			t.Errorf("wrong email request: %v %v", email, err)
			return
		}
		fake.sent <- email.To[0] + ": " + email.Text
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return notify.Service{
		Pool: pool, ExpoURL: server.URL + "/expo",
		Email: notify.Resend{URL: server.URL + "/email", From: "login@example.com"},
	}, fake
}

// Expect checks that exactly these notifications were sent since the last call, in any
// order. Each is written as "ali@example.com: the text", or with the push token of a phone.
func (f Fake) Expect(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	// They are sent in the background, so wait for them, and a moment longer for one too many.
	wait := 10 * time.Second
	for {
		if len(got) >= len(want) {
			wait = 300 * time.Millisecond
		}
		select {
		case one := <-f.sent:
			got = append(got, one)
			continue
		case <-time.After(wait):
		}
		break
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("expected notifications %q, got %q", want, got)
	}
}
