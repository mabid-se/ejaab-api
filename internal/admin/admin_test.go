package admin

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const (
	codeURL      = "/api/v1/admin/auth/email-code"
	verifyURL    = "/api/v1/admin/auth/email-code/verify"
	appCodeURL   = "/api/v1/admin/auth/authenticator/verify"
	logoutURL    = "/api/v1/admin/auth/logout"
	userCodeURL  = "/api/v1/auth/email-code"
	userLoginURL = "/api/v1/auth/email-code/verify"
)

// api is the app login and the admin login with their own database and a fake
// email server. Sana is an admin.
type api struct {
	handler http.Handler
	pool    *pgxpool.Pool
	mu      sync.Mutex // protects codes when requests arrive together
	codes   []string   // every code that was emailed
	down    bool       // true makes the email server fail
}

var sixDigits = regexp.MustCompile(`\b[0-9]{6}\b`)

func newAPI(t *testing.T) *api {
	t.Helper()
	a := &api{pool: testdb.New(t)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.down {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var body struct{ Text string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("wrong email request: %v", err)
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.codes = append(a.codes, sixDigits.FindString(body.Text))
	}))
	t.Cleanup(server.Close)

	login := auth.Service{
		Pool: a.pool, Email: notify.Resend{URL: server.URL}, Secret: []byte("fake-secret-that-is-32-characters"),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+userCodeURL, login.RequestCode)
	mux.HandleFunc("POST "+userLoginURL, login.VerifyCode)
	AddRoutes(mux, login)
	a.handler = httpx.Wrap(mux)
	a.exec(t, "INSERT INTO admin_users (email) VALUES ('sana@example.com')")
	return a
}

// post sends JSON. The body is a list of names and values: "email", "a@b.c".
func (a *api) post(url string, fields ...string) *httptest.ResponseRecorder {
	body := map[string]string{}
	for i := 0; i < len(fields); i += 2 {
		body[fields[i]] = fields[i+1]
	}
	text, _ := json.Marshal(body) // can't fail for a map of texts
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, httptest.NewRequest("POST", url, strings.NewReader(string(text))))
	return rec
}

// exec changes the database directly, for example to move time.
func (a *api) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// count returns the one number that a query finds.
func (a *api) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ask requests a code and returns the one that was emailed, or "" for none.
func (a *api) ask(t *testing.T, url, email string) string {
	t.Helper()
	before := len(a.codes)
	res := a.post(url, "email", email)
	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("expected 204 and no body, got %d %s", res.Code, res.Body)
	}
	if len(a.codes) == before {
		return ""
	}
	return a.codes[before]
}

// later makes every emailed code 2 minutes older, so a new one is allowed.
func (a *api) later(t *testing.T) {
	t.Helper()
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
}

// expectError checks the status, the message and the wrong field ("" for none).
func expectError(t *testing.T, res *httptest.ResponseRecorder, status int, field, message string) {
	t.Helper()
	var body struct {
		Message string
		Errors  []struct{ Field, Message string }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected the error format, got %d %q", res.Code, res.Body)
	}
	gotField, gotMessage := "", body.Message
	if len(body.Errors) == 1 {
		gotField, gotMessage = body.Errors[0].Field, body.Errors[0].Message
	}
	if res.Code != status || gotField != field || gotMessage != message {
		t.Errorf("expected %d %q %q, got %d %s", status, field, message, res.Code, res.Body)
	}
}

func TestOnlyAnAdminIsEmailedACodeButTheAnswerIsTheSame(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.exec(t, "INSERT INTO admin_users (email, deleted_at) VALUES ('omar@example.com', now())")

	// ask checks that everyone gets exactly the same answer.
	if a.ask(t, codeURL, "SANA@example.com") == "" {
		t.Error("expected an email to the admin")
	}
	if a.ask(t, codeURL, "ali@example.com") != "" {
		t.Error("somebody who is not an admin got an email")
	}
	if a.ask(t, codeURL, "omar@example.com") != "" {
		t.Error("a removed admin got an email")
	}
}

func TestAskingTooOftenIsRefusedForAdminsAndOthersAlike(t *testing.T) {
	t.Parallel()
	for _, email := range []string{"sana@example.com", "ali@example.com"} {
		t.Run(email, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			expectWait := func(min, max int) {
				t.Helper()
				emails := len(a.codes)
				res := a.post(codeURL, "email", email)
				expectError(t, res, 429, "", "Too many requests. Please wait and try again.")
				seconds, err := strconv.Atoi(res.Header().Get("Retry-After"))
				if err != nil || seconds < min || seconds > max {
					t.Errorf("expected to wait %d to %d seconds, got %q", min, max, res.Header().Get("Retry-After"))
				}
				if len(a.codes) != emails {
					t.Error("an email was sent")
				}
			}

			a.ask(t, codeURL, email)
			expectWait(45, 60)
			for range 4 {
				a.later(t)
				a.ask(t, codeURL, email)
			}
			a.later(t)
			expectWait(49*60, 50*60) // the first code is 10 minutes old
		})
	}
}

func TestAppAndAdminLoginsHaveSeparateLimits(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for range 5 {
		a.ask(t, userCodeURL, "sana@example.com")
		a.later(t)
	}

	for range 5 {
		if a.ask(t, codeURL, "sana@example.com") == "" {
			t.Fatal("expected an admin code")
		}
		a.later(t)
	}
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '1 hour' WHERE NOT for_admin")
	a.ask(t, userCodeURL, "sana@example.com")
}

func TestAStrangerCannotUseUpTheLimitForEveryAdmin(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for i := range 21 { // all from one internet address
		a.ask(t, codeURL, "stranger"+strconv.Itoa(i)+"@example.com")
	}

	if a.ask(t, codeURL, "sana@example.com") == "" {
		t.Error("expected an email to the admin")
	}
	a.ask(t, userCodeURL, "hafsa@example.com") // app users are not affected either
}

func TestAFailedEmailToAnAdminCanBeRetriedAtOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.down = true
	expectError(t, a.post(codeURL, "email", "sana@example.com"), 503, "", "We could not send the email. Please try again.")

	a.down = false
	a.ask(t, codeURL, "sana@example.com")
}

const badCode = "This code is wrong or has expired. Please ask for a new one."

// stepOne is the answer to a right emailed code.
type stepOne struct {
	LoginToken string
	Setup      *struct{ Key, URL string } // nil when the answer says null
}

// enterCode does step 1: it asks for a code and enters it.
func (a *api) enterCode(t *testing.T) stepOne {
	t.Helper()
	a.later(t)
	res := a.post(verifyURL, "email", "sana@example.com", "code", a.ask(t, codeURL, "sana@example.com"))
	var got stepOne
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != 200 || got.LoginToken == "" {
		t.Fatalf("expected 200 and a login token, got %d %s", res.Code, res.Body)
	}
	return got
}

// wrong returns a code that is not the given one.
func wrong(code string) string {
	if code == "111111" {
		return "222222"
	}
	return "111111"
}

func TestTheFirstLoginGivesASetupKeyButNoAccess(t *testing.T) {
	t.Parallel()
	a := newAPI(t)

	got := a.enterCode(t)

	if got.Setup == nil || !regexp.MustCompile(`^[A-Z2-7]{32}$`).MatchString(got.Setup.Key) {
		t.Fatalf("expected a setup key, got %+v", got.Setup)
	}
	link, err := url.Parse(got.Setup.URL)
	if err != nil {
		t.Fatal(err)
	}
	if link.Scheme != "otpauth" || link.Host != "totp" || link.Path != "/Ejaab Admin:sana@example.com" ||
		link.Query().Get("secret") != got.Setup.Key || link.Query().Get("issuer") != "Ejaab Admin" {
		t.Errorf("wrong setup link %s", got.Setup.URL)
	}
	// Authenticator apps show "+" as a plus sign, so a space must be %20.
	if strings.Contains(got.Setup.URL, "+") {
		t.Errorf("the setup link must not contain +: %s", got.Setup.URL)
	}

	if n := a.count(t, "SELECT count(*) FROM admin_sessions"); n != 0 {
		t.Error("access was given without the authenticator app")
	}
	key, err := base32.StdEncoding.DecodeString(got.Setup.Key)
	if err != nil {
		t.Fatal(err)
	}
	if n := a.count(t, `SELECT count(*) FROM admin_logins WHERE position($1::bytea IN new_totp_key) > 0
		OR token_hash = convert_to($2, 'UTF8')`, key, got.LoginToken); n != 0 {
		t.Error("the key or the login token is readable in the database")
	}
	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE totp_key IS NOT NULL"); n != 0 {
		t.Error("the setup was saved before the app's code was entered")
	}
}

func TestABadEmailedCodeIsRefused(t *testing.T) {
	t.Parallel()
	// Each case gets the right code for Sana and returns the one to enter.
	cases := map[string]func(t *testing.T, a *api, code string) string{
		"wrong": func(t *testing.T, a *api, code string) string { return wrong(code) },
		"over 10 minutes old": func(t *testing.T, a *api, code string) string {
			a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '10 minutes 1 second'")
			return code
		},
		"already used": func(t *testing.T, a *api, code string) string {
			if res := a.post(verifyURL, "email", "sana@example.com", "code", code); res.Code != 200 {
				t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
			}
			return code
		},
		"replaced by a newer one": func(t *testing.T, a *api, code string) string {
			a.later(t)
			for a.ask(t, codeURL, "sana@example.com") == code { // one in a million
				a.later(t)
			}
			return code
		},
		"tried wrongly 5 times": func(t *testing.T, a *api, code string) string {
			for range 5 {
				expectError(t, a.post(verifyURL, "email", "sana@example.com", "code", wrong(code)), 400, "code", badCode)
			}
			return code
		},
		"admin was removed": func(t *testing.T, a *api, code string) string {
			a.exec(t, "UPDATE admin_users SET deleted_at = now()")
			return code
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			code := prepare(t, a, a.ask(t, codeURL, "sana@example.com"))

			res := a.post(verifyURL, "email", "sana@example.com", "code", code)

			expectError(t, res, 400, "code", badCode)
		})
	}
}

func TestACodeForOneLoginDoesNotWorkForTheOther(t *testing.T) {
	t.Parallel()
	a := newAPI(t)

	adminCode := a.ask(t, codeURL, "sana@example.com")
	expectError(t, a.post(userLoginURL, "email", "sana@example.com", "code", adminCode), 400, "code", badCode)

	userCode := a.ask(t, userCodeURL, "sana@example.com")
	if userCode != adminCode { // the same by chance: one in a million
		expectError(t, a.post(verifyURL, "email", "sana@example.com", "code", userCode), 400, "code", badCode)
	}

	// Both still work for their own login, so neither replaced the other.
	if res := a.post(verifyURL, "email", "sana@example.com", "code", adminCode); res.Code != 200 {
		t.Errorf("admin login: got %d %s", res.Code, res.Body)
	}
	if res := a.post(userLoginURL, "email", "sana@example.com", "code", userCode); res.Code != 200 {
		t.Errorf("app login: got %d %s", res.Code, res.Body)
	}
}

const (
	badAppCode = "This code is wrong or already used. Please enter the newest code from your app."
	startAgain = "Your login has expired. Please start again."
)

// phone plays the authenticator app: the code for now, or some steps of 30
// seconds earlier or later. totp_test.go checks these codes against the standard.
func phone(t *testing.T, setupKey string, steps int64) string {
	t.Helper()
	key, err := base32.StdEncoding.DecodeString(setupKey)
	if err != nil {
		t.Fatal(err)
	}
	return totpCode(key, time.Now().Unix()/30+steps)
}

// enterAppCode does step 2 and returns the admin token.
func (a *api) enterAppCode(t *testing.T, loginToken, code string) string {
	t.Helper()
	res := a.post(appCodeURL, "loginToken", loginToken, "code", code)
	var got struct {
		Token     string
		ExpiresAt time.Time
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != 200 || got.Token == "" {
		t.Fatalf("expected 200 and an admin token, got %d %s", res.Code, res.Body)
	}
	if left := time.Until(got.ExpiresAt); left < 12*time.Hour-time.Minute || left > 12*time.Hour+time.Minute {
		t.Errorf("expected 12 hours, got %v", left)
	}
	return got.Token
}

// setUp does Sana's first login and returns the key in her app.
func (a *api) setUp(t *testing.T) string {
	t.Helper()
	first := a.enterCode(t)
	a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
	return first.Setup.Key
}

func TestTheFirstAppCodeSavesTheSetupAndGivesAccess(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.enterCode(t)

	token := a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))

	hash := sha256.Sum256([]byte(token))
	if n := a.count(t, `SELECT count(*) FROM admin_sessions JOIN admin_users ON admin_users.id = admin_id
		WHERE email = 'sana@example.com' AND token_hash = $1
		AND expires_at = admin_sessions.created_at + interval '12 hours'`, hash[:]); n != 1 {
		t.Error("expected one 12-hour session for Sana, with a scrambled token")
	}
}

func TestLaterLoginsUseTheSavedSetupAndNeverShowItAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	key := a.setUp(t)

	a.later(t)
	res := a.post(verifyURL, "email", "sana@example.com", "code", a.ask(t, codeURL, "sana@example.com"))

	if res.Code != 200 || !strings.Contains(res.Body.String(), `"setup":null`) {
		t.Fatalf(`expected 200 and "setup":null, got %d %s`, res.Code, res.Body)
	}
	var second stepOne
	if err := json.Unmarshal(res.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	// The next code, because the current one was used for the setup.
	a.enterAppCode(t, second.LoginToken, phone(t, key, 1))
}

func TestAnUnfinishedSetupCannotReplaceAFinishedOne(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	unfinished := a.enterCode(t)
	key := a.setUp(t)

	res := a.post(appCodeURL, "loginToken", unfinished.LoginToken, "code", phone(t, unfinished.Setup.Key, 1))

	expectError(t, res, 400, "code", badAppCode)
	a.enterAppCode(t, a.enterCode(t).LoginToken, phone(t, key, 1))
}

func TestAWrongOldOrUsedAppCodeIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	key := a.setUp(t)
	a.exec(t, "UPDATE admin_users SET totp_last_step = 0")
	token := a.enterCode(t).LoginToken

	expectError(t, a.post(appCodeURL, "loginToken", token, "code", wrong(phone(t, key, 0))), 400, "code", badAppCode)
	expectError(t, a.post(appCodeURL, "loginToken", token, "code", phone(t, key, -3)), 400, "code", badAppCode)

	used := phone(t, key, 1)
	a.enterAppCode(t, token, used)
	expectError(t, a.post(appCodeURL, "loginToken", a.enterCode(t).LoginToken, "code", used), 400, "code", badAppCode)
}

func TestAnAppCodeWorksOnlyOnceWhenUsedTogether(t *testing.T) {
	a := newAPI(t)
	key := a.setUp(t)
	const count = 5
	tokens := make([]string, count)
	for i := range tokens {
		a.exec(t, "DELETE FROM login_codes") // so the hourly limit doesn't stop this test
		tokens[i] = a.enterCode(t).LoginToken
	}
	code := phone(t, key, 1)

	statuses := make([]int, count)
	var group sync.WaitGroup
	for i, token := range tokens {
		group.Go(func() { statuses[i] = a.post(appCodeURL, "loginToken", token, "code", code).Code })
	}
	group.Wait()

	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 400, 400, 400, 400}) {
		t.Errorf("expected one login and four refusals, got %v", statuses)
	}
}

func TestFiveWrongAppCodesMeanStartingAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.enterCode(t)
	right := phone(t, first.Setup.Key, 1)
	for range 5 {
		res := a.post(appCodeURL, "loginToken", first.LoginToken, "code", wrong(right))
		expectError(t, res, 400, "code", badAppCode)
	}

	expectError(t, a.post(appCodeURL, "loginToken", first.LoginToken, "code", right), 401, "", startAgain)

	a.setUp(t) // starting again works
}

func TestALoginTokenThatCannotBeUsedMeansStartingAgain(t *testing.T) {
	t.Parallel()
	// Each case changes something after step 1.
	cases := map[string]func(t *testing.T, a *api, first *stepOne){
		"over 10 minutes old": func(t *testing.T, a *api, first *stepOne) {
			a.exec(t, "UPDATE admin_logins SET created_at = created_at - interval '10 minutes 1 second'")
		},
		"unknown": func(t *testing.T, a *api, first *stepOne) { first.LoginToken = "unknown" },
		"missing": func(t *testing.T, a *api, first *stepOne) { first.LoginToken = "" },
		"already used": func(t *testing.T, a *api, first *stepOne) {
			a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
		},
		"admin was removed": func(t *testing.T, a *api, first *stepOne) {
			a.exec(t, "UPDATE admin_users SET deleted_at = now()")
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			first := a.enterCode(t)
			change(t, a, &first)
			before := a.count(t, "SELECT count(*) FROM admin_sessions")

			res := a.post(appCodeURL, "loginToken", first.LoginToken, "code", phone(t, first.Setup.Key, 1))

			expectError(t, res, 401, "", startAgain)
			if a.count(t, "SELECT count(*) FROM admin_sessions") != before {
				t.Error("a session was created")
			}
		})
	}
}

func TestTheOwnerCanResetALostPhone(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	oldKey := a.setUp(t)
	started := a.enterCode(t) // step 1 done before the reset
	a.exec(t, "UPDATE admin_users SET totp_key = NULL WHERE email = 'sana@example.com'")

	res := a.post(appCodeURL, "loginToken", started.LoginToken, "code", phone(t, oldKey, 1))
	expectError(t, res, 401, "", startAgain)

	again := a.enterCode(t)
	if again.Setup == nil || again.Setup.Key == oldKey {
		t.Fatal("expected a new setup key")
	}
	a.enterAppCode(t, again.LoginToken, phone(t, again.Setup.Key, 1))
}

func TestABadlyWrittenAppCodeIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, code := range []string{"", "12345", "abcdef"} {
		res := a.post(appCodeURL, "loginToken", "any", "code", code)
		expectError(t, res, 400, "code", "Please enter the 6 digits from your authenticator app.")
	}
}

func TestOldUnfinishedLoginsAreDeleted(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.enterCode(t)
	a.exec(t, "UPDATE admin_logins SET created_at = created_at - interval '24 hours 1 second'")

	a.enterCode(t)

	if n := a.count(t, "SELECT count(*) FROM admin_logins"); n != 1 {
		t.Errorf("expected only the new login, got %d", n)
	}
}

func TestLogsHoldNoPrivateData(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	a := newAPI(t)
	a.down = true
	a.post(codeURL, "email", "sana@example.com")
	a.down = false

	first := a.enterCode(t)
	code := phone(t, first.Setup.Key, 0)
	token := a.enterAppCode(t, first.LoginToken, code)

	if !strings.Contains(logs.String(), "login code not sent") {
		t.Error("expected the failed email in the log")
	}
	for _, private := range []string{"sana", a.codes[0], first.LoginToken, first.Setup.Key, code, token} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log", private)
		}
	}
}

// logout logs out with this Authorization header.
func (a *api) logout(authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", logoutURL, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func TestLoggingOutDeletesOnlyThisAdminToken(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.enterCode(t)
	token := a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
	a.later(t)
	other := a.enterAppCode(t, a.enterCode(t).LoginToken, phone(t, first.Setup.Key, 1))

	// The second time, the token is already logged out.
	for _, header := range []string{"Bearer " + token, "Bearer " + token, "Bearer unknown", ""} {
		res := a.logout(header)
		if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
			t.Errorf("expected 204 and no body, got %d %s", res.Code, res.Body)
		}
	}

	// No endpoint checks the admin token until S1.4.2, so look in the database.
	const find = "SELECT count(*) FROM admin_sessions WHERE token_hash = sha256(convert_to($1, 'UTF8'))"
	if a.count(t, find, token) != 0 {
		t.Error("the token still works after logout")
	}
	if a.count(t, find, other) != 1 {
		t.Error("the other login must stay")
	}
}

func TestAFailedAdminLogoutIsReported(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.pool.Close()

	expectError(t, a.logout("Bearer any"), http.StatusInternalServerError, "", "Something went wrong. Please try again.")
}
