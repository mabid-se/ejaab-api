package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
)

const testSecret = "fake-secret-that-is-32-characters"

// app is the accounts part of the API with its own database.
type app struct {
	handler  http.Handler
	pool     *pgxpool.Pool
	email    *fakeEmail
	notifier notify.Service
	notices  testnotify.Fake
}

func newApp(t *testing.T) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	notifier, notices := testnotify.New(t, pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/account", login.ForUser(Get(pool)))
	mux.HandleFunc("PUT /api/v1/account/type", login.ForUser(SetType(pool)))
	mux.HandleFunc("PUT /api/v1/account/country", login.ForUser(SetCountry(pool)))
	mux.HandleFunc("PUT /api/v1/account/candidate", login.ForUser(SetCandidate(pool)))
	mux.HandleFunc("PUT /api/v1/account/analytics-consent", login.ForUser(SetAnalyticsConsent(pool)))
	mux.HandleFunc("GET "+switchesURL, login.ForUser(GetNotificationSettings(pool)))
	mux.HandleFunc("PUT "+switchesURL, login.ForUser(SetNotificationSettings(pool)))
	mux.HandleFunc("PUT /api/v1/representative", login.ForUser(SetRepresentativeName(pool)))
	mux.HandleFunc("POST /api/v1/representative/candidate", login.ForUser(CreateDraft(pool)))
	mux.HandleFunc("PATCH /api/v1/representative/candidate", login.ForUser(CorrectDraft(pool)))
	mux.HandleFunc("DELETE /api/v1/representative/candidate", login.ForUser(CancelDraft(pool)))
	email := newFakeEmail(t)
	mux.HandleFunc("POST /api/v1/representative/consent-link",
		login.ForUser(CreateConsentLink(pool, notify.Resend{URL: email.url, From: "login@example.com"})))
	mux.HandleFunc("POST /api/v1/links/view", ViewLink(pool))
	mux.HandleFunc("POST /api/v1/links/accept", login.ForUser(AcceptLink(notifier)))
	mux.HandleFunc("POST /api/v1/links/decline", DeclineLink(pool))
	mux.HandleFunc("PUT /api/v1/push-token", login.ForUser(SetPushToken(pool)))
	mux.HandleFunc("POST /api/v1/auth/logout", login.Logout)
	mux.HandleFunc("GET /api/v1/profile/representatives", login.ForUser(ListRepresentatives(pool)))
	mux.HandleFunc("PATCH /api/v1/profile/representatives/{id}", login.ForUser(ChangeRepresentative(notifier, func(context.Context, pgtype.UUID) {})))
	mux.HandleFunc("POST /api/v1/profile/representatives", login.ForUser(InviteRepresentative(notifier)))
	mux.HandleFunc("POST /api/v1/profile/representatives/{id}/confirm", login.ForUser(ConfirmRepresentative(notifier, func(context.Context, pgtype.UUID) {})))
	mux.HandleFunc("DELETE /api/v1/profile/representatives/{id}", login.ForUser(RemoveRepresentative(notifier, func(context.Context, pgtype.UUID) {})))
	mux.HandleFunc("GET /api/v1/profile", login.ForUser(profiles.Get(pool)))
	mux.HandleFunc("PUT /api/v1/profile/texts", login.ForUser(profiles.SetTexts(notifier)))
	mux.HandleFunc("GET /api/v1/profile/history", login.ForUser(profiles.GetHistory(pool)))
	return &app{handler: httpx.Wrap(mux), pool: pool, email: email, notifier: notifier, notices: notices}
}

// signUp creates an account and returns an access token for it.
func (a *app) signUp(t *testing.T, email string) string {
	t.Helper()
	var id string
	err := a.pool.QueryRow(t.Context(), "INSERT INTO accounts (email) VALUES ($1) RETURNING id::text", email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   id,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *app) send(method, url, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// expect checks the status and the whole body of an answer.
func expect(t *testing.T, res *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != body {
		t.Errorf("expected %d %s, got %d %s", status, body, res.Code, got)
	}
}

// expectAccount reads an account without a country and checks its candidate
// details and its type, both written as JSON.
func (a *app) expectAccount(t *testing.T, token, candidate, accountType string) {
	t.Helper()
	needed := "candidate"
	if accountType == `"representative"` {
		needed = "representative"
	}
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK, `{"analyticsConsent":null,"candidate":`+candidate+`,"country":null,"representative":null,"type":`+accountType+`,"verificationNeeded":["`+needed+`"]}`)
}

// expectType checks the type of an account without candidate details.
func (a *app) expectType(t *testing.T, token, want string) {
	t.Helper()
	a.expectAccount(t, token, "null", want)
}

func TestANewAccountHasNoTypeAndNoCountry(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	a.expectType(t, a.signUp(t, "hafsa@example.com"), "null")
}

// choose saves a type and checks that it succeeded.
func (a *app) choose(t *testing.T, token, accountType string) {
	t.Helper()
	expect(t, a.send("PUT", "/api/v1/account/type", token, `{"type":"`+accountType+`"}`), http.StatusNoContent, "")
}

func TestAUserCanChooseEachType(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	farhan := a.signUp(t, "farhan@example.com")

	a.choose(t, hafsa, "candidate")
	a.choose(t, farhan, "representative")

	a.expectType(t, hafsa, `"candidate"`)
	a.expectType(t, farhan, `"representative"`)
}

func TestAWrongChoiceCanBeChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan@example.com")

	a.choose(t, farhan, "candidate")
	a.choose(t, farhan, "representative")
	a.choose(t, farhan, "representative") // the same again is a success too

	a.expectType(t, farhan, `"representative"`)
}

func TestChoosingATypeChangesOnlyYourOwnAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	hafsa := a.signUp(t, "hafsa@example.com")

	a.choose(t, ali, "candidate")

	a.expectType(t, hafsa, "null")
}

func TestAnyOtherTypeIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")

	const badType = `{"errors":[{"field":"type","message":"Please choose candidate or representative."}],"message":"Please check the details you entered.","statusCode":400}`
	const notReadable = `{"errors":[],"message":"The request could not be read.","statusCode":400}`
	cases := []struct{ name, body, want string }{
		{"unknown type", `{"type":"wali"}`, badType},
		{"capital letters", `{"type":"Representative"}`, badType},
		{"empty type", `{"type":""}`, badType},
		{"null type", `{"type":null}`, badType},
		{"no type", `{}`, badType},
		{"not JSON", `representative`, notReadable},
		{"no body", ``, notReadable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.send("PUT", "/api/v1/account/type", hafsa, c.body), http.StatusBadRequest, c.want)
			a.expectType(t, hafsa, `"candidate"`)
		})
	}
}

const serverError = `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`

const logInAgain = `{"errors":[],"message":"Please log in again.","statusCode":401}`

func TestOnlyALoggedInUserCanUseTheAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")

	for _, token := range []string{"", "not-a-token"} {
		expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusUnauthorized, logInAgain)
		expect(t, a.send("PUT", "/api/v1/account/type", token, `{"type":"candidate"}`), http.StatusUnauthorized, logInAgain)
		expect(t, a.sendDetails(token, "male", "2001-03-15"), http.StatusUnauthorized, logInAgain)
		expect(t, a.sendCountry(token, "PK"), http.StatusUnauthorized, logInAgain)
		expect(t, a.sendConsent(token, "true"), http.StatusUnauthorized, logInAgain)
	}
	a.expectType(t, ali, "null")
}

func TestADeletedAccountCannotBeReadOrChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com") // this token still works for 15 minutes
	if _, err := a.pool.Exec(t.Context(), "UPDATE accounts SET deleted_at = now()"); err != nil {
		t.Fatal(err)
	}

	expect(t, a.send("GET", "/api/v1/account", ali, ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("PUT", "/api/v1/account/type", ali, `{"type":"candidate"}`), http.StatusUnauthorized, logInAgain)
	expect(t, a.sendCountry(ali, "PK"), http.StatusUnauthorized, logInAgain)
	expect(t, a.sendConsent(ali, "true"), http.StatusUnauthorized, logInAgain)

	var unchanged bool
	if err := a.pool.QueryRow(t.Context(), "SELECT type IS NULL AND country IS NULL AND analytics_consent IS NULL FROM accounts").Scan(&unchanged); err != nil {
		t.Fatal(err)
	}
	if !unchanged {
		t.Error("the deleted account was changed")
	}
}

func TestADatabaseFailureGivesAGeneralError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	a.pool.Close()

	expect(t, a.send("GET", "/api/v1/account", ali, ""), http.StatusInternalServerError, serverError)
	expect(t, a.send("PUT", "/api/v1/account/type", ali, `{"type":"candidate"}`), http.StatusInternalServerError, serverError)
	expect(t, a.sendDetails(ali, "male", "2001-03-15"), http.StatusInternalServerError, serverError)
	expect(t, a.sendCountry(ali, "PK"), http.StatusInternalServerError, serverError)
	expect(t, a.sendConsent(ali, "true"), http.StatusInternalServerError, serverError)
}

func (a *app) sendDetails(token, gender, dateOfBirth string) *httptest.ResponseRecorder {
	return a.send("PUT", "/api/v1/account/candidate", token, `{"gender":"`+gender+`","dateOfBirth":"`+dateOfBirth+`"}`)
}

// saveDetails saves candidate details and checks that it succeeded.
func (a *app) saveDetails(t *testing.T, token, gender, dateOfBirth string) {
	t.Helper()
	expect(t, a.sendDetails(token, gender, dateOfBirth), http.StatusNoContent, "")
}

func TestACandidateCanSaveTheirDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")

	a.saveDetails(t, hafsa, "female", "2000-05-31")

	a.expectAccount(t, hafsa, `{"dateOfBirth":"2000-05-31","gender":"female"}`, `"candidate"`)
}

// day turns a date like 2026-12-26 into Go's time type.
func day(t *testing.T, date string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

const (
	badDate  = "Please enter a valid date of birth."
	tooYoung = "You must be at least 18 to use Ejaab."
)

func TestOnlyAdultsAreAccepted(t *testing.T) {
	cases := []struct{ name, today, dateOfBirth, want string }{
		{"turns 18 today", "2026-12-26", "2008-12-26", ""},
		{"turns 18 tomorrow", "2026-12-26", "2008-12-27", tooYoung},
		{"born today", "2026-12-26", "2026-12-26", tooYoung},
		{"born tomorrow", "2026-12-26", "2026-12-27", badDate},
		{"exactly 100 years ago", "2026-12-26", "1926-12-26", ""},
		{"over 100 years ago", "2026-12-26", "1926-12-25", badDate},
		{"born on 29 February, 18 on 1 March", "2026-03-01", "2008-02-29", ""},
		{"born on 29 February, still 17 on 28 February", "2026-02-28", "2008-02-29", tooYoung},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, got := checkDateOfBirth(c.dateOfBirth, day(t, c.today).Add(15*time.Hour)); got != c.want {
				t.Errorf("expected %q, got %q", c.want, got)
			}
		})
	}
}

// fieldError is the whole answer when one field is wrong.
func fieldError(field, message string) string {
	return `{"errors":[{"field":"` + field + `","message":"` + message + `"}],"message":"Please check the details you entered.","statusCode":400}`
}

func TestSomeoneUnder18IsRefusedAndCanCorrectTheDate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	a.choose(t, ali, "candidate")
	seventeen := time.Now().UTC().AddDate(-17, 0, 0).Format(time.DateOnly)

	expect(t, a.sendDetails(ali, "male", seventeen), http.StatusBadRequest, fieldError("dateOfBirth", tooYoung))
	a.expectAccount(t, ali, "null", `"candidate"`)

	a.saveDetails(t, ali, "male", "2001-03-15")
	expect(t, a.sendDetails(ali, "male", seventeen), http.StatusBadRequest, fieldError("dateOfBirth", tooYoung))
	a.expectAccount(t, ali, `{"dateOfBirth":"2001-03-15","gender":"male"}`, `"candidate"`)
}

func TestWrongDetailsAreRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")

	badGender := fieldError("gender", "Please choose male or female.")
	badDateOfBirth := fieldError("dateOfBirth", badDate)
	const notReadable = `{"errors":[],"message":"The request could not be read.","statusCode":400}`
	cases := []struct{ name, body, want string }{
		{"unknown gender", `{"gender":"other","dateOfBirth":"2000-05-31"}`, badGender},
		{"capital letters", `{"gender":"Female","dateOfBirth":"2000-05-31"}`, badGender},
		{"no gender", `{"dateOfBirth":"2000-05-31"}`, badGender},
		{"both missing", `{}`, badGender},
		{"no date", `{"gender":"female"}`, badDateOfBirth},
		{"date that does not exist", `{"gender":"female","dateOfBirth":"2001-02-29"}`, badDateOfBirth},
		{"another date format", `{"gender":"female","dateOfBirth":"31/05/2000"}`, badDateOfBirth},
		{"over 100 years ago", `{"gender":"female","dateOfBirth":"1900-05-31"}`, badDateOfBirth},
		{"not JSON", `female`, notReadable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.send("PUT", "/api/v1/account/candidate", hafsa, c.body), http.StatusBadRequest, c.want)
			a.expectAccount(t, hafsa, "null", `"candidate"`)
		})
	}
}

func TestSavingDetailsAgainReplacesThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")

	a.saveDetails(t, hafsa, "male", "2000-05-31")
	a.saveDetails(t, hafsa, "female", "2000-05-13")

	a.expectAccount(t, hafsa, `{"dateOfBirth":"2000-05-13","gender":"female"}`, `"candidate"`)
}

func TestOnlyACandidateCanSaveDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan@example.com")

	const notACandidate = `{"errors":[],"message":"Only a candidate can add these details.","statusCode":409}`
	expect(t, a.sendDetails(farhan, "male", "1970-01-20"), http.StatusConflict, notACandidate)
	a.expectAccount(t, farhan, "null", "null")

	a.choose(t, farhan, "representative")
	expect(t, a.sendDetails(farhan, "male", "1970-01-20"), http.StatusConflict, notACandidate)
	a.expectAccount(t, farhan, "null", `"representative"`)
}

func TestADeletedAccountCannotSaveDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	a.choose(t, ali, "candidate")
	if _, err := a.pool.Exec(t.Context(), "UPDATE accounts SET deleted_at = now()"); err != nil {
		t.Fatal(err)
	}

	expect(t, a.sendDetails(ali, "male", "2001-03-15"), http.StatusUnauthorized, logInAgain)

	var saved int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM candidates").Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved != 0 {
		t.Error("details were saved for a deleted account")
	}
}

func TestACandidateWithDetailsCannotBecomeARepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")

	expect(t, a.send("PUT", "/api/v1/account/type", hafsa, `{"type":"representative"}`), http.StatusConflict,
		`{"errors":[],"message":"You can't change this after adding your details.","statusCode":409}`)
	a.choose(t, hafsa, "candidate") // the same again is still a success

	a.expectAccount(t, hafsa, `{"dateOfBirth":"2000-05-31","gender":"female"}`, `"candidate"`)
}

func TestDetailsAreOnlyYourOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, ali, "candidate")
	a.choose(t, hafsa, "candidate")

	a.saveDetails(t, ali, "male", "2001-03-15")
	a.expectAccount(t, hafsa, "null", `"candidate"`)

	a.saveDetails(t, hafsa, "female", "2000-05-31")
	a.saveDetails(t, ali, "male", "2001-03-16")
	a.expectAccount(t, hafsa, `{"dateOfBirth":"2000-05-31","gender":"female"}`, `"candidate"`)
	a.expectAccount(t, ali, `{"dateOfBirth":"2001-03-16","gender":"male"}`, `"candidate"`)
}

func TestSavingDetailsAndChangingTypeAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")

	for range 30 {
		if _, err := a.pool.Exec(t.Context(), "DELETE FROM candidates"); err != nil {
			t.Fatal(err)
		}
		a.choose(t, hafsa, "candidate")

		// Go idea: "go" starts a function without waiting for it, so the two
		// requests overlap. The WaitGroup then waits until both have finished.
		var both sync.WaitGroup
		both.Go(func() { a.sendDetails(hafsa, "female", "2000-05-31") })
		both.Go(func() { a.send("PUT", "/api/v1/account/type", hafsa, `{"type":"representative"}`) })
		both.Wait()

		var broken bool
		err := a.pool.QueryRow(t.Context(), `SELECT EXISTS (
			SELECT 1 FROM accounts JOIN candidates ON account_id = accounts.id WHERE type = 'representative')`).Scan(&broken)
		if err != nil {
			t.Fatal(err)
		}
		if broken {
			t.Fatal("a representative has candidate details")
		}
	}
}

func (a *app) sendCountry(token, country string) *httptest.ResponseRecorder {
	return a.send("PUT", "/api/v1/account/country", token, `{"country":"`+country+`"}`)
}

// saveCountry saves a country and checks that it succeeded.
func (a *app) saveCountry(t *testing.T, token, country string) {
	t.Helper()
	expect(t, a.sendCountry(token, country), http.StatusNoContent, "")
}

// expectCountry reads an account that has no type yet and checks its country,
// written as JSON.
func (a *app) expectCountry(t *testing.T, token, want string) {
	t.Helper()
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK, `{"analyticsConsent":null,"candidate":null,"country":`+want+`,"representative":null,"type":null,"verificationNeeded":["candidate"]}`)
}

func TestSomeoneInAnOpenCountryCanSaveIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")

	a.saveCountry(t, hafsa, "PK")

	a.expectCountry(t, hafsa, `"PK"`)
}

const countryNotOpen = "Ejaab is not available in your country yet."

func TestSomeoneInAClosedCountryIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal := a.signUp(t, "bilal@example.com")

	for _, country := range []string{"GB", "XX"} { // XX is not a country
		expect(t, a.sendCountry(bilal, country), http.StatusBadRequest, fieldError("country", countryNotOpen))
		a.expectCountry(t, bilal, "null")
	}
}

// setOpenMarkets does what the owner does: change the value in the database.
func (a *app) setOpenMarkets(t *testing.T, value string) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), "UPDATE settings SET value = $1 WHERE key = 'open_markets'", value); err != nil {
		t.Fatal(err)
	}
}

func TestANewlyOpenedCountryIsAcceptedWithoutARestart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal := a.signUp(t, "bilal@example.com")
	expect(t, a.sendCountry(bilal, "GB"), http.StatusBadRequest, fieldError("country", countryNotOpen))

	a.setOpenMarkets(t, "PK,GB")

	a.saveCountry(t, bilal, "GB")
	a.expectCountry(t, bilal, `"GB"`)
}

func TestARefusedCountryDoesNotReplaceTheSavedOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.saveCountry(t, hafsa, "PK")

	expect(t, a.sendCountry(hafsa, "GB"), http.StatusBadRequest, fieldError("country", countryNotOpen))

	a.expectCountry(t, hafsa, `"PK"`)
}

func TestNoCountryIsAcceptedWhenTheSettingCannotBeRead(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")

	a.setOpenMarkets(t, "PK;GB")
	expect(t, a.sendCountry(hafsa, "PK"), http.StatusInternalServerError, serverError)
	a.expectCountry(t, hafsa, "null")

	if _, err := a.pool.Exec(t.Context(), "DELETE FROM settings WHERE key = 'open_markets'"); err != nil {
		t.Fatal(err)
	}
	expect(t, a.sendCountry(hafsa, "PK"), http.StatusInternalServerError, serverError)
	a.expectCountry(t, hafsa, "null")
}

func TestABadlyWrittenCountryIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")

	badCountry := fieldError("country", "Please choose your country.")
	const notReadable = `{"errors":[],"message":"The request could not be read.","statusCode":400}`
	cases := []struct{ name, body, want string }{
		{"full name", `{"country":"Pakistan"}`, badCountry},
		{"small letters", `{"country":"pk"}`, badCountry},
		{"two countries", `{"country":"PK,GB"}`, badCountry},
		{"empty country", `{"country":""}`, badCountry},
		{"null country", `{"country":null}`, badCountry},
		{"no country", `{}`, badCountry},
		{"not JSON", `PK`, notReadable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.send("PUT", "/api/v1/account/country", hafsa, c.body), http.StatusBadRequest, c.want)
			a.expectCountry(t, hafsa, "null")
		})
	}
}

func TestTheSameCheckAppliesToARepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan@example.com")
	a.choose(t, farhan, "representative")

	expect(t, a.sendCountry(farhan, "GB"), http.StatusBadRequest, fieldError("country", countryNotOpen))
	a.expectAccount(t, farhan, "null", `"representative"`)

	a.saveCountry(t, farhan, "PK")
	expect(t, a.send("GET", "/api/v1/account", farhan, ""), http.StatusOK, `{"analyticsConsent":null,"candidate":null,"country":"PK","representative":null,"type":"representative","verificationNeeded":["representative"]}`)
}

func TestACountryIsOnlyYourOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.setOpenMarkets(t, "PK,GB")
	ali := a.signUp(t, "ali@example.com")
	hafsa := a.signUp(t, "hafsa@example.com")

	a.saveCountry(t, ali, "GB")
	a.expectCountry(t, hafsa, "null")

	a.saveCountry(t, hafsa, "PK")
	a.expectCountry(t, ali, `"GB"`)
	a.expectCountry(t, hafsa, `"PK"`)
}

// sendConsent answers the analytics question. The answer is written as JSON.
func (a *app) sendConsent(token, allowed string) *httptest.ResponseRecorder {
	return a.send("PUT", "/api/v1/account/analytics-consent", token, `{"allowed":`+allowed+`}`)
}

// saveConsent answers the analytics question and checks that it succeeded.
func (a *app) saveConsent(t *testing.T, token, allowed string) {
	t.Helper()
	expect(t, a.sendConsent(token, allowed), http.StatusNoContent, "")
}

// expectConsent reads an account that has nothing else saved and checks its
// analytics answer, written as JSON.
func (a *app) expectConsent(t *testing.T, token, want string) {
	t.Helper()
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK, `{"analyticsConsent":`+want+`,"candidate":null,"country":null,"representative":null,"type":null,"verificationNeeded":["candidate"]}`)
}

func TestAUserCanAllowOrRefuseAnalytics(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	ali := a.signUp(t, "ali@example.com")

	a.saveConsent(t, hafsa, "true")
	a.expectConsent(t, hafsa, "true")
	a.expectConsent(t, ali, "null") // an answer is only your own

	a.saveConsent(t, ali, "false")
	a.expectConsent(t, ali, "false")
	a.expectConsent(t, hafsa, "true")
}

// consentTime reads when the only account in the database gave its answer.
func (a *app) consentTime(t *testing.T) time.Time {
	t.Helper()
	var answered time.Time
	if err := a.pool.QueryRow(t.Context(), "SELECT analytics_consent_at FROM accounts").Scan(&answered); err != nil {
		t.Fatal(err)
	}
	return answered
}

func TestAnalyticsCanBeSwitchedOffLater(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.saveConsent(t, hafsa, "true")
	first := a.consentTime(t)

	a.saveConsent(t, hafsa, "false")

	a.expectConsent(t, hafsa, "false")
	if second := a.consentTime(t); !second.After(first) {
		t.Errorf("expected a time after %v, got %v", first, second)
	}
}

func TestRefusingAnalyticsBlocksNothingElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")

	a.saveConsent(t, hafsa, "false")

	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	a.saveCountry(t, hafsa, "PK")
	expect(t, a.send("GET", "/api/v1/account", hafsa, ""), http.StatusOK,
		`{"analyticsConsent":false,"candidate":{"dateOfBirth":"2000-05-31","gender":"female"},"country":"PK","representative":null,"type":"candidate","verificationNeeded":["candidate"]}`)
}

func TestAnUnclearAnalyticsAnswerIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.saveConsent(t, hafsa, "true")

	noAnswer := fieldError("allowed", "Please choose yes or no.")
	const notReadable = `{"errors":[],"message":"The request could not be read.","statusCode":400}`
	cases := []struct{ name, body, want string }{
		{"no answer", `{}`, noAnswer},
		{"null answer", `{"allowed":null}`, noAnswer},
		{"text", `{"allowed":"false"}`, notReadable},
		{"number", `{"allowed":0}`, notReadable},
		{"not JSON", `no`, notReadable},
		{"no body", ``, notReadable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.send("PUT", "/api/v1/account/analytics-consent", hafsa, c.body), http.StatusBadRequest, c.want)
			a.expectConsent(t, hafsa, "true")
		})
	}
}

func TestCorrectingTheGenderEmptiesHijabAndBeard(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.signUp(t, "hafsa@example.com"), a.signUp(t, "ali@example.com")
	a.choose(t, hafsa, "candidate")
	a.choose(t, ali, "candidate")
	// answers returns the hijab, beard and sect answers of one account.
	answers := func(email string) string {
		t.Helper()
		var text string
		err := a.pool.QueryRow(t.Context(), `SELECT concat_ws(' ', coalesce(hijab, '-'), coalesce(beard::text, '-'), sect)
			FROM candidates JOIN accounts ON accounts.id = account_id WHERE email = $1`, email).Scan(&text)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	a.saveDetails(t, ali, "male", "2001-03-15")
	if _, err := a.pool.Exec(t.Context(), `UPDATE candidates SET sect = 'sunni',
		hijab = CASE WHEN gender = 'female' THEN 'niqab' END, beard = CASE WHEN gender = 'male' THEN true END`); err != nil {
		t.Fatal(err)
	}

	// A new date of birth alone changes nothing else.
	a.saveDetails(t, hafsa, "female", "2000-06-01")
	a.saveDetails(t, ali, "male", "2001-03-16")
	if h, b := answers("hafsa@example.com"), answers("ali@example.com"); h != "niqab - sunni" || b != "- true sunni" {
		t.Errorf("the answers changed without a new gender: %q and %q", h, b)
	}

	a.saveDetails(t, hafsa, "male", "2000-06-01")
	a.saveDetails(t, ali, "female", "2001-03-16")
	if h, b := answers("hafsa@example.com"), answers("ali@example.com"); h != "- - sunni" || b != "- - sunni" {
		t.Errorf("expected empty hijab and beard answers, got %q and %q", h, b)
	}
}

// Only a man can prefer a hijab and only a woman a beard, so a corrected gender
// removes that preference.
func TestCorrectingTheGenderRemovesTheHijabOrBeardPreference(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.signUp(t, "hafsa@example.com"), a.signUp(t, "ali@example.com")
	a.choose(t, hafsa, "candidate")
	a.choose(t, ali, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	a.saveDetails(t, ali, "male", "2001-03-15")
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, CASE gender WHEN 'male' THEN 'hijab' ELSE 'beard' END, 'preferred', ARRAY['x'] FROM candidates
		UNION ALL SELECT id, 'sect', 'preferred', ARRAY['sunni'] FROM candidates`); err != nil {
		t.Fatal(err)
	}
	// expectFields compares the fields that one account has preferences for.
	expectFields := func(email, want string) {
		t.Helper()
		var got string
		err := a.pool.QueryRow(t.Context(), `SELECT string_agg(field, ' ' ORDER BY field) FROM preferences
			JOIN candidates ON candidates.id = candidate_id JOIN accounts ON accounts.id = account_id
			WHERE email = $1`, email).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: expected preferences for %q, got %q", email, want, got)
		}
	}

	a.saveDetails(t, hafsa, "female", "2000-06-01") // only a new date of birth
	expectFields("hafsa@example.com", "beard sect")

	a.saveDetails(t, hafsa, "male", "2000-06-01")
	expectFields("hafsa@example.com", "sect")
	expectFields("ali@example.com", "hijab sect") // his gender did not change
	a.saveDetails(t, ali, "female", "2001-03-15")
	expectFields("ali@example.com", "sect")
}
