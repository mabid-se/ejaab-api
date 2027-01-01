package admin

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/options"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	codeURL      = "/api/v1/admin/auth/email-code"
	verifyURL    = "/api/v1/admin/auth/email-code/verify"
	appCodeURL   = "/api/v1/admin/auth/authenticator/verify"
	logoutURL    = "/api/v1/admin/auth/logout"
	meURL        = "/api/v1/admin/me"
	banURL       = "/only-for-admins-who-may-ban"
	onlyUsersURL = "/only-for-users"
	userCodeURL  = "/api/v1/auth/email-code"
	userLoginURL = "/api/v1/auth/email-code/verify"

	userCountryURL = "/api/v1/account/country"
	userListURL    = "/api/v1/option-lists/"
)

// api is the app login and the admin login with their own database and a fake
// email server. Sana is an admin.
type api struct {
	handler http.Handler
	pool    *pgxpool.Pool
	mu      sync.Mutex // protects codes when requests arrive together
	codes   []string   // every code that was emailed
	down    bool       // true makes the email server fail
	bans    int        // how often the ban endpoint did its work

	photos, idImages, chatImages storage.Bucket // off, unless a test sets them
	idFiles                      *testr2.Fake   // the files behind idImages
	fingerprintKey               []byte
	notices                      testnotify.Fake // the notifications that users got by email
	expoURL                      string          // a fake Expo, if a test sets it
}

var sixDigits = regexp.MustCompile(`\b[0-9]{6}\b`)

func newAPI(t *testing.T) *api {
	t.Helper()
	return newAPIWith(t, &api{})
}

// newAPIWith is newAPI with file storage and a fingerprint key, for the identity checks.
func newAPIWith(t *testing.T, a *api) *api {
	t.Helper()
	a.pool = testdb.New(t)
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
	mux.HandleFunc("PUT "+userCountryURL, login.ForUser(accounts.SetCountry(a.pool)))
	mux.HandleFunc("GET "+userListURL+"{list}", login.ForUser(options.Get(a.pool)))
	notifier, notices := testnotify.New(t, a.pool)
	notifier.ExpoURL, a.notices = a.expoURL, notices
	AddRoutes(mux, login, a.photos, a.idImages, a.chatImages, a.fingerprintKey, notifier, chat.NewLive(a.pool, a.chatImages))
	// Two endpoints that exist only here. The first needs a permission, because
	// no real endpoint does yet. The second is for users of the app.
	mux.HandleFunc("POST "+banURL, service{Service: login}.requires(banUsers,
		func(w http.ResponseWriter, r *http.Request, admin db.GetLoggedInAdminRow) { a.bans++ }))
	mux.HandleFunc("GET "+onlyUsersURL, login.ForUser(
		func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {}))
	a.handler = httpx.Wrap(mux)
	a.exec(t, "INSERT INTO admin_users (email, role) VALUES ('sana@example.com', 'super_admin')")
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
	a.exec(t, "INSERT INTO admin_users (email, role, deleted_at) VALUES ('omar@example.com', 'moderator', now())")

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

// enterCode does step 1 for Sana.
func (a *api) enterCode(t *testing.T) stepOne {
	t.Helper()
	return a.enterCodeFor(t, "sana@example.com")
}

// enterCodeFor does step 1: it asks for a code and enters it.
func (a *api) enterCodeFor(t *testing.T, email string) stepOne {
	t.Helper()
	a.later(t)
	res := a.post(verifyURL, "email", email, "code", a.ask(t, codeURL, email))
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

	a.expectOK(t, token)
	a.pool.Close()
	a.call("GET", meURL, "Bearer "+token)

	for _, cause := range []string{"login code not sent", "admin token not checked"} {
		if !strings.Contains(logs.String(), cause) {
			t.Errorf("expected %q in the log", cause)
		}
	}
	for _, private := range []string{"sana", a.codes[0], first.LoginToken, first.Setup.Key, code, token} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log", private)
		}
	}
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
		res := a.call("POST", logoutURL, header)
		if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
			t.Errorf("expected 204 and no body, got %d %s", res.Code, res.Body)
		}
	}

	expectError(t, a.call("GET", meURL, "Bearer "+token), http.StatusUnauthorized, "", logInAgain)
	if res := a.call("GET", meURL, "Bearer "+other); res.Code != http.StatusOK {
		t.Errorf("the other login must stay, got %d %s", res.Code, res.Body)
	}
}

func TestAFailedAdminLogoutIsReported(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.pool.Close()

	expectError(t, a.call("POST", logoutURL, "Bearer any"), http.StatusInternalServerError, "", "Something went wrong. Please try again.")
}

func TestAnAdminNeedsAKnownRole(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for name, sql := range map[string]string{
		"no role":      "INSERT INTO admin_users (email) VALUES ('omar@example.com')",
		"empty role":   "INSERT INTO admin_users (email, role) VALUES ('omar@example.com', NULL)",
		"unknown role": "INSERT INTO admin_users (email, role) VALUES ('omar@example.com', 'owner')",
	} {
		// 23502 is Postgres's code for a missing value, 23514 for a failed CHECK.
		var refused *pgconn.PgError
		_, err := a.pool.Exec(t.Context(), sql)
		if !errors.As(err, &refused) || (refused.Code != "23502" && refused.Code != "23514") {
			t.Errorf("%s: expected the database to refuse it, got %v", name, err)
		}
	}
}

// logIn gives an admin a token without the two login steps, which have their
// own tests.
func (a *api) logIn(t *testing.T, email string) string {
	t.Helper()
	token := "token-of-" + email
	a.exec(t, `INSERT INTO admin_sessions (admin_id, token_hash, expires_at)
		SELECT id, sha256(convert_to($1, 'UTF8')), now() + interval '12 hours' FROM admin_users WHERE email = $2`, token, email)
	return token
}

// call sends a request without a body and with this Authorization header.
func (a *api) call(method, url, authorization string) *httptest.ResponseRecorder {
	return a.send(method, url, authorization, "")
}

// send is call with a body.
func (a *api) send(method, url, authorization, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// expectMe checks the whole answer of GET /api/v1/admin/me.
func (a *api) expectMe(t *testing.T, token, email, role string, permissions ...string) {
	t.Helper()
	res := a.call("GET", meURL, "Bearer "+token)
	want, _ := json.Marshal(map[string]any{"email": email, "role": role, "permissions": permissions})
	if got := strings.TrimSpace(res.Body.String()); res.Code != http.StatusOK || got != string(want) {
		t.Errorf("expected 200 %s, got %d %s", want, res.Code, got)
	}
}

func TestASuperAdminSeesWhoTheyAreAndEveryPermission(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.enterCode(t)
	token := a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0)) // a real login

	a.expectMe(t, token, "sana@example.com", "super_admin",
		"view_id_documents", "review_identity", "review_profiles", "view_reported_chats", "view_sect_reports",
		"warn_users", "ban_users", "review_appeals", "view_user_activity", "view_users", "open_safety_archive",
		"manage_settings", "manage_option_lists", "hard_delete", "manage_admins", "view_audit_log")
}

func TestEachRoleHasExactlyItsPermissions(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	// Written out by hand from the table in the spec, column by column.
	for role, permissions := range map[string][]string{
		"super_admin": {"view_id_documents", "review_identity", "review_profiles", "view_reported_chats",
			"view_sect_reports", "warn_users", "ban_users", "review_appeals", "view_user_activity", "view_users",
			"open_safety_archive", "manage_settings", "manage_option_lists", "hard_delete", "manage_admins",
			"view_audit_log"},
		"admin": {"view_id_documents", "review_identity", "review_profiles", "view_reported_chats",
			"view_sect_reports", "warn_users", "ban_users", "review_appeals", "view_user_activity", "view_users",
			"open_safety_archive", "manage_settings", "manage_option_lists", "view_audit_log"},
		"senior_moderator": {"review_profiles", "view_reported_chats", "view_sect_reports", "warn_users",
			"ban_users", "review_appeals", "view_user_activity", "view_users", "open_safety_archive"},
		"moderator":            {"review_profiles", "view_reported_chats", "warn_users", "view_user_activity", "view_users"},
		"verification_officer": {"view_id_documents", "review_identity", "view_users"},
		"support":              {"view_users"},
	} {
		a.exec(t, "UPDATE admin_users SET role = $1", role)
		a.expectMe(t, token, "sana@example.com", role, permissions...)
	}
}

const (
	notAllowed = "You do not have permission to do this."
	logInAgain = "Please log in again."
)

func TestOnlyARoleWithThePermissionCanBan(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.exec(t, "INSERT INTO admin_users (email, role) VALUES ('omar@example.com', 'moderator')")

	expectError(t, a.call("POST", banURL, "Bearer "+a.logIn(t, "omar@example.com")), http.StatusForbidden, "", notAllowed)
	if a.bans != 0 {
		t.Error("a moderator banned somebody")
	}

	res := a.call("POST", banURL, "Bearer "+a.logIn(t, "sana@example.com"))
	if res.Code != http.StatusOK || a.bans != 1 {
		t.Errorf("expected a super admin to ban once, got %d and %d bans", res.Code, a.bans)
	}
}

func TestAChangedRoleCountsFromTheNextRequest(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.exec(t, "INSERT INTO admin_users (email, role) VALUES ('omar@example.com', 'senior_moderator')")
	token := a.logIn(t, "omar@example.com")
	if res := a.call("POST", banURL, "Bearer "+token); res.Code != http.StatusOK {
		t.Fatalf("expected a senior moderator to ban, got %d %s", res.Code, res.Body)
	}

	a.exec(t, "UPDATE admin_users SET role = 'support' WHERE email = 'omar@example.com'")

	expectError(t, a.call("POST", banURL, "Bearer "+token), http.StatusForbidden, "", notAllowed)
	a.expectMe(t, token, "omar@example.com", "support", "view_users")
}

func TestARemovedAdminIsRefusedAtOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	a.expectOK(t, token)

	a.exec(t, "UPDATE admin_users SET deleted_at = now()")

	a.expectLogInAgain(t, "Bearer "+token)
}

func TestAnAdminTokenThatCannotBeUsedIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	for _, header := range []string{"", "Bearer ", "Bearer unknown", token} { // the last one has no "Bearer"
		a.expectLogInAgain(t, header)
	}

	a.exec(t, "UPDATE admin_sessions SET expires_at = expires_at - interval '11 hours 59 minutes'")
	a.expectOK(t, token)
	a.exec(t, "UPDATE admin_sessions SET expires_at = expires_at - interval '1 minute'")
	a.expectLogInAgain(t, "Bearer "+token)
}

func TestAppAndAdminTokensDoNotWorkForEachOther(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	res := a.post(userLoginURL, "email", "hafsa@example.com", "code", a.ask(t, userCodeURL, "hafsa@example.com"))
	var hafsa struct{ AccessToken, RefreshToken string }
	if err := json.Unmarshal(res.Body.Bytes(), &hafsa); err != nil || hafsa.AccessToken == "" || hafsa.RefreshToken == "" {
		t.Fatalf("expected app tokens, got %d %s", res.Code, res.Body)
	}
	if res := a.call("GET", onlyUsersURL, "Bearer "+hafsa.AccessToken); res.Code != http.StatusOK {
		t.Fatalf("the app token must work in the app, got %d", res.Code)
	}

	a.expectLogInAgain(t, "Bearer "+hafsa.AccessToken)
	a.expectLogInAgain(t, "Bearer "+hafsa.RefreshToken)

	admin := a.logIn(t, "sana@example.com")
	expectError(t, a.call("GET", onlyUsersURL, "Bearer "+admin), http.StatusUnauthorized, "", logInAgain)
}

func TestAnAdminIsNotLetInWhenTheDatabaseIsDown(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.pool.Close()

	for method, url := range map[string]string{"GET": meURL, "POST": banURL} {
		expectError(t, a.call(method, url, "Bearer any"), http.StatusInternalServerError, "", "Something went wrong. Please try again.")
	}
	if a.bans != 0 {
		t.Error("the endpoint did its work")
	}
}

// expectOK checks that the token still opens an admin endpoint.
func (a *api) expectOK(t *testing.T, token string) {
	t.Helper()
	if res := a.call("GET", meURL, "Bearer "+token); res.Code != http.StatusOK {
		t.Errorf("expected 200, got %d %s", res.Code, res.Body)
	}
}

// expectLogInAgain checks that both kinds of admin endpoint refuse this header.
func (a *api) expectLogInAgain(t *testing.T, authorization string) {
	t.Helper()
	bans := a.bans
	expectError(t, a.call("GET", meURL, authorization), http.StatusUnauthorized, "", logInAgain)
	expectError(t, a.call("POST", banURL, authorization), http.StatusUnauthorized, "", logInAgain)
	if a.bans != bans {
		t.Error("the endpoint did its work")
	}
}

const adminsURL = "/api/v1/admin/admins"

// addAdmins puts admins straight in the database: "omar", "moderator".
func (a *api) addAdmins(t *testing.T, namesAndRoles ...string) {
	t.Helper()
	for i := 0; i < len(namesAndRoles); i += 2 {
		a.exec(t, "INSERT INTO admin_users (email, role) VALUES ($1, $2)", namesAndRoles[i]+"@example.com", namesAndRoles[i+1])
	}
}

// idOf returns an admin's ID, also of a removed one.
func (a *api) idOf(t *testing.T, email string) string {
	t.Helper()
	var id string
	if err := a.pool.QueryRow(t.Context(), "SELECT id::text FROM admin_users WHERE email = $1", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// expectJSON checks the status and the whole body.
func expectJSON(t *testing.T, res *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != want {
		t.Errorf("expected %d %s, got %d %s", status, want, res.Code, got)
	}
}

func TestASuperAdminSeesEveryCurrentAdmin(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator", "bilal", "super_admin", "zara", "support")
	a.exec(t, "UPDATE admin_users SET deleted_at = now() WHERE email = 'zara@example.com'")

	res := a.call("GET", adminsURL, "Bearer "+a.logIn(t, "sana@example.com"))

	expectJSON(t, res, http.StatusOK, `{"data":[`+
		`{"id":"`+a.idOf(t, "bilal@example.com")+`","email":"bilal@example.com","role":"super_admin"},`+
		`{"id":"`+a.idOf(t, "omar@example.com")+`","email":"omar@example.com","role":"moderator"},`+
		`{"id":"`+a.idOf(t, "sana@example.com")+`","email":"sana@example.com","role":"super_admin"}`+
		`],"meta":{"page":1,"pageSize":3,"total":3}}`)
}

func TestAnAddedAdminCanLogInAndMustSetUpTheirAuthenticator(t *testing.T) {
	t.Parallel()
	a := newAPI(t)

	res := a.send("POST", adminsURL, "Bearer "+a.logIn(t, "sana@example.com"), `{"email":"Hafsa@example.com","role":"support"}`)

	if res.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d %s", res.Code, res.Body)
	}
	expectJSON(t, res, http.StatusCreated, `{"id":"`+a.idOf(t, "hafsa@example.com")+`","email":"hafsa@example.com","role":"support"}`)
	first := a.enterCodeFor(t, "hafsa@example.com")
	if first.Setup == nil {
		t.Fatal("expected a new authenticator setup")
	}
	token := a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
	a.expectMe(t, token, "hafsa@example.com", "support", "view_users")
}

func TestSomebodyWhoIsAlreadyAnAdminCannotBeAddedAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana := "Bearer " + a.logIn(t, "sana@example.com")

	for _, email := range []string{"omar@example.com", "OMAR@example.com"} {
		res := a.send("POST", adminsURL, sana, `{"email":"`+email+`","role":"support"}`)
		expectError(t, res, http.StatusBadRequest, "email", "This person is already an admin.")
	}

	a.expectMe(t, a.logIn(t, "omar@example.com"), "omar@example.com", "moderator",
		"review_profiles", "view_reported_chats", "warn_users", "view_user_activity", "view_users")
}

func TestAnAdminWithABadEmailOrRoleIsNotAdded(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := "Bearer " + a.logIn(t, "sana@example.com")

	for body, want := range map[string][2]string{
		`{"email":"hafsa@","role":"support"}`:            {"email", "Please enter a valid email address."},
		`{"role":"support"}`:                             {"email", "Please enter a valid email address."},
		`{"email":"hafsa@example.com"}`:                  {"role", "Please choose a role."},
		`{"email":"hafsa@example.com","role":"owner"}`:   {"role", "Please choose a role."},
		`{"email":"hafsa@example.com","role":"Support"}`: {"role", "Please choose a role."},
		`not JSON`: {"", "The request could not be read."},
	} {
		expectError(t, a.send("POST", adminsURL, sana, body), http.StatusBadRequest, want[0], want[1])
	}

	if n := a.count(t, "SELECT count(*) FROM admin_users"); n != 1 {
		t.Errorf("expected only Sana, got %d admins", n)
	}
}

func TestAnAdminsNewRoleCountsFromTheirNextRequest(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana, omar := "Bearer "+a.logIn(t, "sana@example.com"), a.logIn(t, "omar@example.com")
	id := a.idOf(t, "omar@example.com")

	for _, body := range []string{`{}`, `{"role":"owner"}`} {
		expectError(t, a.send("PATCH", adminsURL+"/"+id, sana, body), http.StatusBadRequest, "role", "Please choose a role.")
	}
	expectError(t, a.send("PATCH", adminsURL+"/"+id, sana, "not JSON"), http.StatusBadRequest, "", "The request could not be read.")
	res := a.send("PATCH", adminsURL+"/"+id, sana, `{"role":"support"}`)

	expectJSON(t, res, http.StatusOK, `{"id":"`+id+`","email":"omar@example.com","role":"support"}`)
	a.expectMe(t, omar, "omar@example.com", "support", "view_users")
}

func TestARemovedAdminIsLoggedOutAndCannotLogInAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana, omar := "Bearer "+a.logIn(t, "sana@example.com"), a.logIn(t, "omar@example.com")
	unfinished := a.enterCodeFor(t, "omar@example.com")

	res := a.call("DELETE", adminsURL+"/"+a.idOf(t, "omar@example.com"), sana)

	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("expected 204 and no body, got %d %s", res.Code, res.Body)
	}
	a.expectLogInAgain(t, "Bearer "+omar)
	res = a.post(appCodeURL, "loginToken", unfinished.LoginToken, "code", phone(t, unfinished.Setup.Key, 0))
	expectError(t, res, http.StatusUnauthorized, "", startAgain)
	a.later(t)
	if a.ask(t, codeURL, "omar@example.com") != "" {
		t.Error("a removed admin got a login code")
	}
	// The row stays (DEC-076), but nothing that could let him in does.
	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE email = 'omar@example.com' AND deleted_at IS NOT NULL"); n != 1 {
		t.Error("expected a soft delete")
	}
	if n := a.count(t, `SELECT (SELECT count(*) FROM admin_logins) +
		(SELECT count(*) FROM admin_sessions JOIN admin_users ON admin_users.id = admin_id WHERE email = 'omar@example.com')`); n != 0 {
		t.Errorf("expected no session or unfinished login, got %d", n)
	}
}

func TestAnUnknownOrRemovedAdminCannotBeChanged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	a.exec(t, "UPDATE admin_users SET deleted_at = now() WHERE email = 'omar@example.com'")
	sana := "Bearer " + a.logIn(t, "sana@example.com")

	for _, id := range []string{a.idOf(t, "omar@example.com"), "00000000-0000-4000-8000-000000000000", "not-an-id"} {
		expectError(t, a.send("PATCH", adminsURL+"/"+id, sana, `{"role":"support"}`), http.StatusNotFound, "", "Admin not found.")
		expectError(t, a.call("DELETE", adminsURL+"/"+id, sana), http.StatusNotFound, "", "Admin not found.")
	}
}

func TestNobodyCanChangeOrRemoveThemselves(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "bilal", "super_admin") // so Sana is not the last one
	token := a.logIn(t, "sana@example.com")
	url := adminsURL + "/" + a.idOf(t, "sana@example.com")
	const refused = "You cannot change or remove yourself. Please ask another Super Admin."

	expectError(t, a.send("PATCH", url, "Bearer "+token, `{"role":"support"}`), http.StatusConflict, "", refused)
	expectError(t, a.call("DELETE", adminsURL+"/"+strings.ToUpper(a.idOf(t, "sana@example.com")), "Bearer "+token), http.StatusConflict, "", refused)

	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE role = 'super_admin' AND deleted_at IS NULL"); n != 2 {
		t.Errorf("expected 2 super admins, got %d", n)
	}
	a.expectOK(t, token)
}

func TestARemovedAdminCanBeAddedAgainButMustSetUpAgain(t *testing.T) {
	t.Parallel()
	// Until now the owner removed admins in the database, which left their logins.
	for name, remove := range map[string]func(t *testing.T, a *api, id, sana string){
		"removed in the dashboard": func(t *testing.T, a *api, id, sana string) {
			if res := a.call("DELETE", adminsURL+"/"+id, sana); res.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d %s", res.Code, res.Body)
			}
		},
		"removed in the database": func(t *testing.T, a *api, id, sana string) {
			a.exec(t, "UPDATE admin_users SET deleted_at = now() WHERE id = $1", id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			a.addAdmins(t, "omar", "moderator")
			sana, id := "Bearer "+a.logIn(t, "sana@example.com"), a.idOf(t, "omar@example.com")
			unfinished := a.enterCodeFor(t, "omar@example.com")
			first := a.enterCodeFor(t, "omar@example.com")
			oldToken := a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
			remove(t, a, id, sana)

			res := a.send("POST", adminsURL, sana, `{"email":"omar@example.com","role":"support"}`)

			expectJSON(t, res, http.StatusCreated, `{"id":"`+id+`","email":"omar@example.com","role":"support"}`)
			a.expectLogInAgain(t, "Bearer "+oldToken)
			res = a.post(appCodeURL, "loginToken", unfinished.LoginToken, "code", phone(t, unfinished.Setup.Key, 1))
			expectError(t, res, http.StatusUnauthorized, "", startAgain)
			again := a.enterCodeFor(t, "omar@example.com")
			if again.Setup == nil || again.Setup.Key == first.Setup.Key {
				t.Fatal("expected a new authenticator setup")
			}
			// The same 30 seconds as his last code: a new key starts from zero.
			token := a.enterAppCode(t, again.LoginToken, phone(t, again.Setup.Key, 0))
			a.expectMe(t, token, "omar@example.com", "support", "view_users")
		})
	}
}

func TestTwoSuperAdminsCannotRemoveEachOtherAtTheSameMoment(t *testing.T) {
	const support = `{"role":"support"}`
	for name, methods := range map[string][2]string{
		"both remove":              {"DELETE", "DELETE"},
		"both change the role":     {"PATCH", "PATCH"},
		"one removes, one changes": {"DELETE", "PATCH"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			a.addAdmins(t, "bilal", "super_admin")
			sanaURL, bilalURL := adminsURL+"/"+a.idOf(t, "sana@example.com"), adminsURL+"/"+a.idOf(t, "bilal@example.com")

			for range 30 { // the requests must overlap, so one try could miss a mistake
				a.exec(t, "DELETE FROM admin_sessions")
				a.exec(t, "UPDATE admin_users SET role = 'super_admin', deleted_at = NULL")
				sana, bilal := "Bearer "+a.logIn(t, "sana@example.com"), "Bearer "+a.logIn(t, "bilal@example.com")

				var bySana, byBilal *httptest.ResponseRecorder
				var group sync.WaitGroup
				group.Go(func() { bySana = a.send(methods[0], bilalURL, sana, support) })
				group.Go(func() { byBilal = a.send(methods[1], sanaURL, bilal, support) })
				group.Wait()

				loser, winner := bySana, methods[1]
				if bySana.Code < 300 {
					loser, winner = byBilal, methods[0]
				}
				if winner == "DELETE" {
					expectError(t, loser, http.StatusUnauthorized, "", logInAgain)
				} else {
					expectError(t, loser, http.StatusForbidden, "", notAllowed)
				}
				if n := a.count(t, "SELECT count(*) FROM admin_users WHERE role = 'super_admin' AND deleted_at IS NULL"); n != 1 {
					t.Fatalf("expected 1 super admin, got %d", n)
				}
			}
		})
	}
}

// callEveryAdminsEndpoint tries to list, add, change and remove admins.
func (a *api) callEveryAdminsEndpoint(omarID, authorization string) []*httptest.ResponseRecorder {
	return []*httptest.ResponseRecorder{
		a.call("GET", adminsURL, authorization),
		a.send("POST", adminsURL, authorization, `{"email":"hafsa@example.com","role":"support"}`),
		a.send("PATCH", adminsURL+"/"+omarID, authorization, `{"role":"support"}`),
		a.call("DELETE", adminsURL+"/"+omarID, authorization),
	}
}

func TestOnlyASuperAdminCanManageAdmins(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator", "ali", "support")
	omarID, ali := a.idOf(t, "omar@example.com"), "Bearer "+a.logIn(t, "ali@example.com")

	for _, role := range []string{"admin", "senior_moderator", "moderator", "verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'ali@example.com'", role)
		for _, res := range a.callEveryAdminsEndpoint(omarID, ali) {
			expectError(t, res, http.StatusForbidden, "", notAllowed)
		}
	}
	for _, res := range a.callEveryAdminsEndpoint(omarID, "") {
		expectError(t, res, http.StatusUnauthorized, "", logInAgain)
	}

	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE deleted_at IS NULL"); n != 3 {
		t.Errorf("expected 3 admins, got %d", n)
	}
	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE email = 'omar@example.com' AND role = 'moderator'"); n != 1 {
		t.Error("Omar's role changed")
	}
}

func TestAdminsCannotBeManagedWhenTheDatabaseIsDown(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.pool.Close()

	for _, res := range a.callEveryAdminsEndpoint("00000000-0000-4000-8000-000000000000", "Bearer any") {
		expectError(t, res, http.StatusInternalServerError, "", "Something went wrong. Please try again.")
	}
}

func TestAFailedChangeChangesNothingAndLogsNoEmail(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	token := a.logIn(t, "sana@example.com")
	// This trigger makes the database refuse to delete sessions, which is the last
	// step of both adding and removing.
	a.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'refused by the test'; END $$`)
	a.exec(t, "CREATE TRIGGER refuse BEFORE DELETE ON admin_sessions FOR EACH STATEMENT EXECUTE FUNCTION refuse()")

	add := a.send("POST", adminsURL, "Bearer "+token, `{"email":"hafsa@example.com","role":"support"}`)
	remove := a.call("DELETE", adminsURL+"/"+a.idOf(t, "omar@example.com"), "Bearer "+token)

	for _, res := range []*httptest.ResponseRecorder{add, remove} {
		expectError(t, res, http.StatusInternalServerError, "", "Something went wrong. Please try again.")
	}
	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE deleted_at IS NULL"); n != 2 {
		t.Errorf("expected Sana and Omar, got %d admins", n)
	}
	for _, cause := range []string{"admin not added", "admin not changed", "refused by the test"} {
		if !strings.Contains(logs.String(), cause) {
			t.Errorf("expected %q in the log", cause)
		}
	}
	for _, private := range []string{"sana", "omar", "hafsa", token} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log", private)
		}
	}
}

func TestALoginThatFinishesDuringARemovalGivesNoAccess(t *testing.T) {
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana, url := "Bearer "+a.logIn(t, "sana@example.com"), adminsURL+"/"+a.idOf(t, "omar@example.com")

	for range 20 { // the requests must overlap, so one try could miss a mistake
		a.exec(t, "DELETE FROM login_codes") // so the hourly limit doesn't stop this test
		a.exec(t, "UPDATE admin_users SET deleted_at = NULL, totp_key = NULL, totp_last_step = 0 WHERE email = 'omar@example.com'")
		login := a.enterCodeFor(t, "omar@example.com")
		code := phone(t, login.Setup.Key, 0)

		var finish, remove *httptest.ResponseRecorder
		var group sync.WaitGroup
		group.Go(func() { finish = a.post(appCodeURL, "loginToken", login.LoginToken, "code", code) })
		group.Go(func() { remove = a.call("DELETE", url, sana) })
		group.Wait()

		// The login may win or lose, but neither request may fail.
		if remove.Code != http.StatusNoContent || (finish.Code != http.StatusOK && finish.Code != http.StatusUnauthorized) {
			t.Fatalf("got %d for the removal and %d for the login", remove.Code, finish.Code)
		}
		if n := a.count(t, "SELECT count(*) FROM admin_sessions JOIN admin_users ON admin_users.id = admin_id WHERE email = 'omar@example.com'"); n != 0 {
			t.Fatal("a removed admin still has a session")
		}
	}
}
