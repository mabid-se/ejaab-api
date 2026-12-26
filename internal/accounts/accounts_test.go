package accounts

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const testSecret = "fake-secret-that-is-32-characters"

// app is the accounts part of the API with its own database.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
}

func newApp(t *testing.T) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/account", login.ForUser(Get(pool)))
	mux.HandleFunc("PUT /api/v1/account/type", login.ForUser(SetType(pool)))
	return &app{handler: httpx.Wrap(mux), pool: pool}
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

// expectType reads the account and checks its type, written as JSON.
func (a *app) expectType(t *testing.T, token, want string) {
	t.Helper()
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK, `{"type":`+want+`}`)
}

func TestANewAccountHasNoType(t *testing.T) {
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

const logInAgain = `{"errors":[],"message":"Please log in again.","statusCode":401}`

func TestOnlyALoggedInUserCanUseTheAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")

	for _, token := range []string{"", "not-a-token"} {
		expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusUnauthorized, logInAgain)
		expect(t, a.send("PUT", "/api/v1/account/type", token, `{"type":"candidate"}`), http.StatusUnauthorized, logInAgain)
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

	var unchanged bool
	if err := a.pool.QueryRow(t.Context(), "SELECT type IS NULL FROM accounts").Scan(&unchanged); err != nil {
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

	const serverError = `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`
	expect(t, a.send("GET", "/api/v1/account", ali, ""), http.StatusInternalServerError, serverError)
	expect(t, a.send("PUT", "/api/v1/account/type", ali, `{"type":"candidate"}`), http.StatusInternalServerError, serverError)
}
