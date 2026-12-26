package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const (
	codeURL    = "/api/v1/auth/email-code"
	verifyURL  = "/api/v1/auth/email-code/verify"
	refreshURL = "/api/v1/auth/refresh"
	logoutURL  = "/api/v1/auth/logout"
	testSecret = "fake-secret-that-is-32-characters"
)

// app is the login part of the API with its own database and a fake email server.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
	mu      sync.Mutex // protects emails when requests arrive together
	emails  []email    // every email that was sent
	down    bool       // true makes the email server fail
	google  *fakeProvider
	apple   *fakeProvider
}

type email struct{ to, code string }

var sixDigits = regexp.MustCompile(`\b[0-9]{6}\b`)

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{pool: testdb.New(t)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.down {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var body struct {
			To   []string
			Text string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.To) != 1 {
			t.Errorf("wrong email request: %v", err)
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.emails = append(a.emails, email{body.To[0], sixDigits.FindString(body.Text)})
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	a.google = newFakeProvider(t, NewGoogle([]string{"ejaab-web", "ejaab-ios"}))
	a.apple = newFakeProvider(t, NewApple([]string{"app.ejaab"}))
	service := Service{
		Pool:   a.pool,
		Email:  notify.Resend{URL: server.URL},
		Google: a.google.settings,
		Apple:  a.apple.settings,
		Secret: []byte(testSecret),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+codeURL, service.RequestCode)
	mux.HandleFunc("POST "+verifyURL, service.VerifyCode)
	mux.HandleFunc("POST "+googleURL, service.LogInWithGoogle)
	mux.HandleFunc("POST "+appleURL, service.LogInWithApple)
	mux.HandleFunc("POST "+refreshURL, service.Refresh)
	mux.HandleFunc("POST "+logoutURL, service.Logout)
	// An endpoint for logged-in users that exists only here. It answers with the
	// account it was given.
	mux.HandleFunc("GET /only-for-users", service.ForUser(
		func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
			w.Write([]byte(accountID.String()))
		}))
	a.handler = httpx.Wrap(mux)
	return a
}

// post sends JSON from the internet address 192.0.2.1, a made-up one.
func (a *app) post(url, body string) *httptest.ResponseRecorder {
	return a.postFrom("192.0.2.1", url, body)
}

func (a *app) postFrom(ip, url, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", url, strings.NewReader(body))
	req.RemoteAddr = ip + ":5000"
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// requestCode asks for a code and returns the one that was emailed.
func (a *app) requestCode(t *testing.T, address string) string {
	t.Helper()
	before := len(a.emails)
	res := a.post(codeURL, `{"email":"`+address+`"}`)
	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("expected 204 and no body, got %d %s", res.Code, res.Body)
	}
	if len(a.emails) != before+1 {
		t.Fatalf("expected one new email, got %d", len(a.emails)-before)
	}
	sent := a.emails[before]
	if sent.to != strings.ToLower(address) || sent.code == "" {
		t.Fatalf("expected a 6-digit code for %s, got %+v", address, sent)
	}
	return sent.code
}

// exec changes the database directly, for example to move time.
func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// Go idea: t.Parallel lets tests run at the same time. Each has its own database,
// so they can't disturb each other.
func TestAskingForACodeEmailsItWithOrWithoutAnAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "INSERT INTO accounts (email) VALUES ('ali@example.com')")

	// requestCode checks that both get exactly the same answer.
	a.requestCode(t, "hafsa@example.com")
	code := a.requestCode(t, "ali@example.com")

	var readable bool
	err := a.pool.QueryRow(t.Context(),
		"SELECT bool_or(position(convert_to($1, 'UTF8') IN code_hash) > 0) FROM login_codes", code).Scan(&readable)
	if err != nil {
		t.Fatal(err)
	}
	if readable {
		t.Error("the code is readable in the database")
	}
}

type tokens struct{ AccessToken, RefreshToken string }

func codeBody(address, code string) string {
	return `{"email":"` + address + `","code":"` + code + `"}`
}

// login enters a code and returns the tokens.
func (a *app) login(t *testing.T, address, code string) tokens {
	t.Helper()
	res := a.post(verifyURL, codeBody(address, code))
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	var got tokens
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.AccessToken == "" || got.RefreshToken == "" {
		t.Fatalf("expected two tokens, got %s", res.Body)
	}
	return got
}

// accountIn checks an access token and returns the account ID inside it.
func accountIn(t *testing.T, accessToken string) string {
	t.Helper()
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(accessToken, claims, func(*jwt.Token) (any, error) {
		return []byte(testSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		t.Fatalf("the access token is not valid: %v", err)
	}
	if len(claims) != 3 {
		t.Errorf("expected only the account and two times, got %v", claims)
	}
	created, _ := claims["iat"].(float64)
	expires, _ := claims["exp"].(float64)
	if expires-created != 15*60 {
		t.Errorf("expected 15 minutes, got %v seconds", expires-created)
	}
	id, _ := claims["sub"].(string)
	return id
}

func TestTheRightCodeCreatesAnAccountAndLogsIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	got := a.login(t, "hafsa@example.com", a.requestCode(t, "hafsa@example.com"))

	var accountID, address string
	var days float64
	var readable bool
	err := a.pool.QueryRow(t.Context(), `
		SELECT accounts.id::text, email, extract(epoch FROM expires_at - sessions.created_at) / 86400,
		       refresh_token_hash = convert_to($1, 'UTF8')
		FROM sessions JOIN accounts ON accounts.id = account_id`, got.RefreshToken,
	).Scan(&accountID, &address, &days, &readable)
	if err != nil {
		t.Fatal(err)
	}
	if address != "hafsa@example.com" || accountIn(t, got.AccessToken) != accountID {
		t.Errorf("the access token is not for the new account of %s", address)
	}
	if days != 90 {
		t.Errorf("expected a session of 90 days, got %v", days)
	}
	if readable {
		t.Error("the refresh token is readable in the database")
	}
}

func TestCapitalLettersInTheEmailGiveTheSameAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")

	second := a.login(t, "ALI@example.com", a.requestCode(t, "ALI@example.com"))

	if accountIn(t, first.AccessToken) != accountIn(t, second.AccessToken) {
		t.Error("expected the same account both times")
	}
	if first.RefreshToken == second.RefreshToken {
		t.Error("expected a new refresh token for each login")
	}
}

// expectError checks the status, the message and the wrong field ("" for none).
func expectError(t *testing.T, res *httptest.ResponseRecorder, status int, field, message string) {
	t.Helper()
	var body struct {
		StatusCode int
		Message    string
		Errors     []struct{ Field, Message string }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected the error format, got %d %q", res.Code, res.Body)
	}
	if res.Code != status || body.StatusCode != status {
		t.Errorf("expected status %d, got %d %s", status, res.Code, res.Body)
	}
	if field == "" {
		if body.Message != message || body.Errors == nil || len(body.Errors) != 0 {
			t.Errorf("expected message %q, got %s", message, res.Body)
		}
		return
	}
	if len(body.Errors) != 1 || body.Errors[0].Field != field || !strings.Contains(body.Errors[0].Message, message) {
		t.Errorf("expected field %q with %q, got %s", field, message, res.Body)
	}
}

const badCode = "This code is wrong or has expired. Please ask for a new one."

// wrong returns a code that is not the given one.
func wrong(code string) string {
	if code == "111111" {
		return "222222"
	}
	return "111111"
}

func TestABadCodeDoesNotLogIn(t *testing.T) {
	t.Parallel()
	// Each case gets the right code for Ali and returns the one to enter.
	cases := map[string]func(t *testing.T, a *app, code string) string{
		"wrong": func(t *testing.T, a *app, code string) string { return wrong(code) },
		"over 10 minutes old": func(t *testing.T, a *app, code string) string {
			a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '10 minutes 1 second'")
			return code
		},
		"already used": func(t *testing.T, a *app, code string) string {
			a.login(t, "ali@example.com", code)
			a.exec(t, "DELETE FROM sessions")
			return code
		},
		"replaced by a newer one": func(t *testing.T, a *app, code string) string {
			a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
			for a.requestCode(t, "ali@example.com") == code { // one in a million
				a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
			}
			return code
		},
		"sent to somebody else": func(t *testing.T, a *app, code string) string {
			a.exec(t, "UPDATE login_codes SET email = 'hafsa@example.com'")
			return code
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			code := prepare(t, a, a.requestCode(t, "ali@example.com"))

			res := a.post(verifyURL, codeBody("ali@example.com", code))

			expectError(t, res, 400, "code", badCode)
			var sessions int
			if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&sessions); err != nil {
				t.Fatal(err)
			}
			if sessions != 0 {
				t.Error("a session was created")
			}
		})
	}
}

func TestFiveWrongCodesBlockTheRightOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	code := a.requestCode(t, "ali@example.com")
	for range 5 {
		expectError(t, a.post(verifyURL, codeBody("ali@example.com", wrong(code))), 400, "code", badCode)
	}

	expectError(t, a.post(verifyURL, codeBody("ali@example.com", code)), 400, "code", badCode)

	// A new code works again.
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
	a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
}

func TestFourWrongCodesStillAllowTheRightOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	code := a.requestCode(t, "ali@example.com")
	for range 4 {
		a.post(verifyURL, codeBody("ali@example.com", wrong(code)))
	}

	a.login(t, "ali@example.com", code)
}

func TestOneCodeLogsInOnlyOnceWhenUsedTogether(t *testing.T) {
	a := newApp(t)
	body := codeBody("ali@example.com", a.requestCode(t, "ali@example.com"))

	if got := a.together(10, verifyURL, func(int) string { return body }); got[200] != 1 || got[400] != 9 {
		t.Errorf("expected 1 login and 9 refusals, got %v", got)
	}
}

// together sends many requests at the same moment and counts each status.
//
// Go idea: "go" starts a function that runs at the same time as the others (a
// goroutine). WaitGroup.Go does that, and Wait waits until all have finished.
func (a *app) together(count int, url string, body func(i int) string) map[int]int {
	statuses := make([]int, count)
	var group sync.WaitGroup
	for i := range count {
		group.Go(func() { statuses[i] = a.post(url, body(i)).Code })
	}
	group.Wait()
	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	return counts
}

const mustWait = "Too many requests. Please wait and try again."

// expectWait checks for a refusal that says how long to wait, and no email.
func (a *app) expectWait(t *testing.T, res *httptest.ResponseRecorder, emails, min, max int) {
	t.Helper()
	expectError(t, res, 429, "", mustWait)
	seconds, err := strconv.Atoi(res.Header().Get("Retry-After"))
	if err != nil || seconds < min || seconds > max {
		t.Errorf("expected to wait %d to %d seconds, got %q", min, max, res.Header().Get("Retry-After"))
	}
	if len(a.emails) != emails {
		t.Errorf("expected %d emails, got %d", emails, len(a.emails))
	}
}

func TestASecondCodeWithin60SecondsIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.requestCode(t, "ali@example.com")

	a.expectWait(t, a.post(codeURL, `{"email":"ali@example.com"}`), 1, 45, 60)

	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '60 seconds'")
	a.requestCode(t, "ali@example.com")
}

func TestASixthCodeWithinAnHourIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for range 5 {
		a.requestCode(t, "ali@example.com")
		a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
	}

	// The first code is 10 minutes old, so 50 minutes are left.
	a.expectWait(t, a.post(codeURL, `{"email":"ali@example.com"}`), 5, 49*60, 50*60)

	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '50 minutes'")
	a.requestCode(t, "ali@example.com")
}

func TestA21stCodeFromOneInternetAddressIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range 20 {
		a.requestCode(t, fmt.Sprintf("user%d@example.com", i))
	}

	a.expectWait(t, a.post(codeURL, `{"email":"hafsa@example.com"}`), 20, 59*60, 60*60)

	if res := a.postFrom("192.0.2.2", codeURL, `{"email":"hafsa@example.com"}`); res.Code != 204 {
		t.Errorf("another internet address should still get a code, got %d", res.Code)
	}
}

func TestLimitsHoldWhenRequestsArriveTogether(t *testing.T) {
	a := newApp(t)

	sameEmail := a.together(10, codeURL, func(int) string { return `{"email":"ali@example.com"}` })
	if sameEmail[204] != 1 || sameEmail[429] != 9 {
		t.Errorf("expected 1 code for one email, got %v", sameEmail)
	}
	// One of the 20 codes for this internet address is already used.
	sameIP := a.together(25, codeURL, func(i int) string { return fmt.Sprintf(`{"email":"user%d@example.com"}`, i) })
	if sameIP[204] != 19 || sameIP[429] != 6 {
		t.Errorf("expected 19 more codes for one internet address, got %v", sameIP)
	}
}

func TestOldCodesAreDeleted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.requestCode(t, "ali@example.com")
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '24 hours 1 second'")

	a.requestCode(t, "hafsa@example.com")

	var left string
	if err := a.pool.QueryRow(t.Context(), "SELECT string_agg(email, ',') FROM login_codes").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "hafsa@example.com" {
		t.Errorf("expected only the new code, got %s", left)
	}
}

func TestAFailedEmailCanBeRetriedAtOnce(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	a := newApp(t)
	a.down = true

	res := a.post(codeURL, `{"email":"hafsa@example.com"}`)

	expectError(t, res, 503, "", "We could not send the email. Please try again.")
	if !strings.Contains(logs.String(), "500") {
		t.Errorf("expected Resend's status in the log, got %q", logs.String())
	}
	a.down = false
	code := a.requestCode(t, "hafsa@example.com")
	got := a.login(t, "hafsa@example.com", code)
	for _, private := range []string{"hafsa", code, got.AccessToken, got.RefreshToken, "192.0.2.1"} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log", private)
		}
	}
}

func TestBadInputNamesTheWrongField(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	long := strings.Repeat("a", 250) + "@example.com"
	cases := []struct{ name, url, body, field string }{
		{"no email", codeURL, `{}`, "email"},
		{"email without @", codeURL, `{"email":"hafsa.example.com"}`, "email"},
		{"email without a dot", codeURL, `{"email":"hafsa@example"}`, "email"},
		{"two emails", codeURL, `{"email":"hafsa@example.com,ali@example.com"}`, "email"},
		{"email with a hidden character", codeURL, `{"email":"hafsa\u0000@example.com"}`, "email"},
		{"email too long", codeURL, `{"email":"` + long + `"}`, "email"},
		{"bad email with a code", verifyURL, codeBody("hafsa", "012345"), "email"},
		{"no code", verifyURL, `{"email":"hafsa@example.com"}`, "code"},
		{"5 digits", verifyURL, codeBody("hafsa@example.com", "01234"), "code"},
		{"letters", verifyURL, codeBody("hafsa@example.com", "abcdef"), "code"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			message := "Please enter a valid email address."
			if c.field == "code" {
				message = "Please enter the 6 digits from the email."
			}
			expectError(t, a.post(c.url, c.body), 400, c.field, message)
		})
	}
	if len(a.emails) != 0 {
		t.Errorf("expected no emails, got %d", len(a.emails))
	}
}

func TestABodyThatIsNotUsableJSONIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	huge := `{"email":"hafsa@example.com","extra":"` + strings.Repeat("a", 1<<20) + `"}`
	for name, body := range map[string]string{"empty": "", "not JSON": "hello", "code as a number": `{"email":"hafsa@example.com","code":123456}`, "huge": huge} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.post(verifyURL, body), 400, "", "The request could not be read.")
		})
	}
}

func refreshBody(refreshToken string) string {
	return `{"refreshToken":"` + refreshToken + `"}`
}

// refresh swaps a refresh token for a new access token.
func (a *app) refresh(t *testing.T, refreshToken string) string {
	t.Helper()
	res := a.post(refreshURL, refreshBody(refreshToken))
	var got map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	if len(got) != 1 || got["accessToken"] == "" {
		t.Fatalf("expected only an access token, got %s", res.Body)
	}
	return got["accessToken"]
}

func TestARefreshTokenGivesANewAccessTokenForTheSameAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	a.login(t, "hafsa@example.com", a.requestCode(t, "hafsa@example.com"))

	// Twice, because the refresh token stays the same.
	for range 2 {
		access := a.refresh(t, ali.RefreshToken)
		if accountIn(t, access) != accountIn(t, ali.AccessToken) {
			t.Error("the new access token is not for Ali's account")
		}
	}
}

func TestRefreshingRestartsThe90Days(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	a.exec(t, "UPDATE sessions SET expires_at = now() + interval '10 days'")

	a.refresh(t, ali.RefreshToken)

	// 89 days later the same token still works.
	a.exec(t, "UPDATE sessions SET expires_at = expires_at - interval '89 days'")
	a.refresh(t, ali.RefreshToken)
	var days float64
	err := a.pool.QueryRow(t.Context(), "SELECT extract(epoch FROM expires_at - now()) / 86400 FROM sessions").Scan(&days)
	if err != nil {
		t.Fatal(err)
	}
	if days < 89.99 || days > 90 {
		t.Errorf("expected 90 days from now, got %v", days)
	}
}

func TestARefreshTokenThatCannotBeUsedIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	cases := []struct{ name, sql, body string }{
		{"unknown", "", refreshBody("unknown")},
		{"missing", "", "{}"},
		{"access token instead", "", refreshBody(ali.AccessToken)},
		{"expired", "UPDATE sessions SET expires_at = now() - interval '1 second'", refreshBody(ali.RefreshToken)},
		{"account deleted", "UPDATE accounts SET deleted_at = now()", refreshBody(ali.RefreshToken)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Each case starts from a login that works.
			a.exec(t, "UPDATE sessions SET expires_at = now() + interval '1 day'")
			a.exec(t, "UPDATE accounts SET deleted_at = NULL")
			if c.sql != "" {
				a.exec(t, c.sql)
			}

			expectError(t, a.post(refreshURL, c.body), http.StatusUnauthorized, "", "Please log in again.")
		})
	}
}

func TestADatabaseFailureDoesNotLogTheUserOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.pool.Close()

	for _, url := range []string{refreshURL, logoutURL} {
		expectError(t, a.post(url, refreshBody("any")), http.StatusInternalServerError, "",
			"Something went wrong. Please try again.")
	}
}

func (a *app) logout(t *testing.T, body string) {
	t.Helper()
	res := a.post(logoutURL, body)
	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("expected 204 and no body, got %d %s", res.Code, res.Body)
	}
}

func TestLoggingOutOnOnePhoneKeepsTheOtherLoggedIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
	second := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))

	a.logout(t, refreshBody(first.RefreshToken))

	expectError(t, a.post(refreshURL, refreshBody(first.RefreshToken)), http.StatusUnauthorized, "", "Please log in again.")
	a.refresh(t, second.RefreshToken)
}

func TestLoggingOutAgainGivesTheSameSuccess(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))

	for _, body := range []string{refreshBody(ali.RefreshToken), refreshBody(ali.RefreshToken), refreshBody("unknown"), "{}"} {
		a.logout(t, body)
	}
}

// openForUsers calls the endpoint for logged-in users with this header.
func (a *app) openForUsers(authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/only-for-users", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func TestAnAccessTokenTellsTheEndpointWhoTheUserIs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))

	res := a.openForUsers("Bearer " + ali.AccessToken)

	if res.Code != http.StatusOK || res.Body.String() != accountIn(t, ali.AccessToken) {
		t.Errorf("expected Ali's account, got %d %s", res.Code, res.Body)
	}
}

func TestABadAccessTokenIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com"))
	id := accountIn(t, ali.AccessToken)

	// sign makes a token for Ali's account that is wrong in one way.
	sign := func(method jwt.SigningMethod, key any, claims jwt.MapClaims) string {
		token, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token
	}
	later := time.Now().Add(time.Minute).Unix()
	parts := strings.Split(ali.AccessToken, ".")
	otherParts := strings.Split(sign(jwt.SigningMethodHS256, []byte("another-key"),
		jwt.MapClaims{"sub": "00000000-0000-0000-0000-000000000001", "exp": later}), ".")

	cases := []struct{ name, header string }{
		{"missing", ""},
		{"without Bearer", ali.AccessToken},
		{"refresh token instead", "Bearer " + ali.RefreshToken},
		{"expired", sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"sub": id, "exp": time.Now().Unix() - 1})},
		{"never expires", sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"sub": id})},
		{"account changed", "Bearer " + parts[0] + "." + otherParts[1] + "." + parts[2]},
		{"another key", sign(jwt.SigningMethodHS256, []byte("another-key"), jwt.MapClaims{"sub": id, "exp": later})},
		{"not signed", sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, jwt.MapClaims{"sub": id, "exp": later})},
		{"no account", sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"exp": later})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, a.openForUsers(c.header), http.StatusUnauthorized, "", "Please log in again.")
		})
	}
}
