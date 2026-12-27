package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

const (
	pushURL    = "/api/v1/push-token"
	hafsaPhone = "ExponentPushToken[fake-phone-of-hafsa]"
	secondOne  = "ExponentPushToken[fake-second-phone]"
)

// logIn starts a login on one phone and returns its refresh token.
func (a *app) logIn(t *testing.T, email, phone string) string {
	t.Helper()
	refresh := "fake-refresh-token-" + email + "-" + phone
	_, err := a.pool.Exec(t.Context(), `INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
		SELECT id, $2, now() + interval '90 days' FROM accounts WHERE email = $1`, email, auth.HashToken(refresh))
	if err != nil {
		t.Fatal(err)
	}
	return refresh
}

func phone(pushToken, refreshToken string) string {
	return `{"pushToken":"` + pushToken + `","refreshToken":"` + refreshToken + `"}`
}

func (a *app) register(t *testing.T, token, pushToken, refreshToken string) {
	t.Helper()
	expect(t, a.send("PUT", pushURL, token, phone(pushToken, refreshToken)), http.StatusNoContent, "")
}

// expectNotified sends a notification to one user and checks who received it: phones,
// or an email address when there is no phone.
func (a *app) expectNotified(t *testing.T, email string, want ...string) {
	t.Helper()
	got := make(chan []string, 1)
	expo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var messages []struct{ To string }
		if err := json.NewDecoder(r.Body).Decode(&messages); err != nil {
			t.Errorf("wrong Expo request: %v", err)
		}
		var phones []string
		var tickets []map[string]string
		for _, message := range messages {
			phones = append(phones, message.To)
			tickets = append(tickets, map[string]string{"status": "ok", "id": "fake-receipt"})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": tickets})
		got <- phones
	}))
	defer expo.Close()
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct{ To []string }
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Errorf("wrong email request: %v", err)
		}
		got <- message.To
	}))
	defer resend.Close()

	var id pgtype.UUID
	if err := a.pool.QueryRow(t.Context(), "SELECT id FROM accounts WHERE email = $1", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	notify.Service{Pool: a.pool, ExpoURL: expo.URL, Email: notify.Resend{URL: resend.URL}}.Send(id, notify.ProfileChanged)

	select {
	case receivers := <-got:
		slices.Sort(receivers)
		slices.Sort(want)
		if !slices.Equal(receivers, want) {
			t.Errorf("expected %q to be notified, got %q", want, receivers)
		}
	case <-time.After(10 * time.Second):
		t.Errorf("expected %q to be notified, got nobody", want)
	}
}

func TestEveryRegisteredPhoneIsNotified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	first, second := a.logIn(t, "hafsa@example.com", "first"), a.logIn(t, "hafsa@example.com", "second")

	a.register(t, hafsa, hafsaPhone, first)
	a.expectNotified(t, "hafsa@example.com", hafsaPhone)

	a.register(t, hafsa, secondOne, second)
	a.register(t, hafsa, secondOne, second) // the same again changes nothing
	a.expectNotified(t, "hafsa@example.com", hafsaPhone, secondOne)
}

func TestANewTokenOfTheSamePhoneReplacesTheOldOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	login := a.logIn(t, "hafsa@example.com", "first")

	a.register(t, hafsa, hafsaPhone, login)
	a.register(t, hafsa, "ExponentPushToken[fake-new-token]", login)

	a.expectNotified(t, "hafsa@example.com", "ExponentPushToken[fake-new-token]")
}

func TestAPhoneGetsNothingAfterItsLoginEnds(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	first, second := a.logIn(t, "hafsa@example.com", "first"), a.logIn(t, "hafsa@example.com", "second")
	a.register(t, hafsa, hafsaPhone, first)
	a.register(t, hafsa, secondOne, second)

	expect(t, a.send("POST", "/api/v1/auth/logout", "", `{"refreshToken":"`+first+`"}`), http.StatusNoContent, "")
	a.expectNotified(t, "hafsa@example.com", secondOne)

	a.exec(t, "UPDATE sessions SET expires_at = now()")
	a.expectNotified(t, "hafsa@example.com", "hafsa@example.com") // no phone is left, so an email
	expect(t, a.send("PUT", pushURL, hafsa, phone(secondOne, second)), http.StatusUnauthorized, logInAgain)
}

func TestAPhoneBelongsToWhoeverLoggedInLast(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.signUp(t, "hafsa@example.com"), a.signUp(t, "ali@example.com")
	a.register(t, hafsa, hafsaPhone, a.logIn(t, "hafsa@example.com", "shared"))

	a.register(t, ali, hafsaPhone, a.logIn(t, "ali@example.com", "shared"))

	a.expectNotified(t, "ali@example.com", hafsaPhone)
	a.expectNotified(t, "hafsa@example.com", "hafsa@example.com")
}

func TestAPhoneIsOnlyRegisteredForYourOwnLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.signUp(t, "hafsa@example.com"), a.signUp(t, "ali@example.com")
	login := a.logIn(t, "hafsa@example.com", "first")

	for name, res := range map[string]*httptest.ResponseRecorder{
		"someone else's login": a.send("PUT", pushURL, ali, phone(hafsaPhone, login)),
		"unknown login":        a.send("PUT", pushURL, hafsa, phone(hafsaPhone, "unknown")),
		"no refresh token":     a.send("PUT", pushURL, hafsa, `{"pushToken":"`+hafsaPhone+`"}`),
		"not logged in":        a.send("PUT", pushURL, "", phone(hafsaPhone, login)),
	} {
		t.Run(name, func(t *testing.T) { expect(t, res, http.StatusUnauthorized, logInAgain) })
	}
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'hafsa@example.com'")
	expect(t, a.send("PUT", pushURL, hafsa, phone(hafsaPhone, login)), http.StatusUnauthorized, logInAgain)
	a.expectCount(t, 0, "push_tokens")
}

func TestABadlyWrittenPushTokenIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	login := a.logIn(t, "hafsa@example.com", "first")

	for _, bad := range []string{
		"", "fake-phone", "ExponentPushToken[]", "ExponentPushToken[a b]", "ExponentPushToken[a", "xExponentPushToken[a]", `ExponentPushToken[a\u0000]`,
	} {
		expect(t, a.send("PUT", pushURL, hafsa, phone(bad, login)), http.StatusBadRequest, fieldError("pushToken", "This phone could not be registered."))
	}
	a.expectCount(t, 0, "push_tokens")
}

func TestRegisteringAPhoneTwiceAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	login := a.logIn(t, "hafsa@example.com", "first")

	var both sync.WaitGroup
	for _, token := range []string{hafsaPhone, secondOne} {
		both.Go(func() { a.register(t, hafsa, token, login) })
	}
	both.Wait()

	a.expectCount(t, 1, "push_tokens")
}

func TestRegisteringAPhoneWhenTheDatabaseIsDown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.pool.Close()

	expect(t, a.send("PUT", pushURL, hafsa, phone(hafsaPhone, "fake")), http.StatusInternalServerError, serverError)
}
