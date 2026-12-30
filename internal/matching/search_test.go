package matching

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	testSecret = "fake-secret-that-is-32-characters"
	searchURL  = "/api/v1/search"

	noPermission  = `{"errors":[],"message":"You do not have permission to do this.","statusCode":403}`
	chooseOptions = "Please choose from the options."
	wrongRange    = "Please enter a valid range."
)

// app is the matching part of the API with its own database.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
	now     time.Time // the clock of the recommendations
}

func newApp(t *testing.T) *app {
	t.Helper()
	_, photos := testr2.New(t)
	return newAppWith(t, photos)
}

func newAppWith(t *testing.T, photos storage.Bucket) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	a := &app{pool: pool, now: firstNight}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+searchURL, login.ForUser(Search(pool, photos)))
	mux.HandleFunc("GET /api/v1/candidates/{id}", login.ForUser(OpenProfile(pool, photos)))
	mux.HandleFunc("POST "+preferencesURL+"/{field}/effect", login.ForUser(PreviewMandatory(pool)))
	mux.HandleFunc("GET "+selectedURL, login.ForUser(ListSelectedUsers(pool, photos)))
	mux.HandleFunc("PUT "+selectedURL+"/{id}", login.ForUser(SelectUser(pool)))
	mux.HandleFunc("DELETE "+selectedURL+"/{id}", login.ForUser(UnselectUser(pool)))
	mux.HandleFunc("GET "+recommendationsURL, login.ForUser(ListRecommendations(pool, photos, func() time.Time { return a.now })))
	mux.HandleFunc("GET "+closeMatchesURL, login.ForUser(ListCloseMatches(pool, photos, func() time.Time { return a.now })))
	mux.HandleFunc("GET "+notInterestedURL, login.ForUser(ListNotInterested(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/not-interested", login.ForUser(MarkNotInterested(pool)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/not-interested", login.ForUser(UndoNotInterested(pool)))
	mux.HandleFunc("GET "+shortlistURL, login.ForUser(ListShortlist(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/shortlist", login.ForUser(AddToShortlist(pool)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/shortlist", login.ForUser(RemoveFromShortlist(pool)))
	a.handler = httpx.Wrap(mux)
	return a
}

// query runs SQL that returns one text.
func (a *app) query(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var text string
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// signUp creates an account and returns an access token for it.
func (a *app) signUp(t *testing.T, name, accountType string) string {
	t.Helper()
	id := a.query(t, "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK') RETURNING id::text",
		email(name), accountType)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   id,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func email(name string) string { return strings.ToLower(name) + "@example.com" }

// candidate signs up someone of 26 in Lahore, whom others can find. Each one is newer
// than the one before.
func (a *app) candidate(t *testing.T, name, gender string) string {
	t.Helper()
	token := a.signUp(t, name, "candidate")
	a.exec(t, `INSERT INTO candidates (account_id, first_name, last_name, gender, date_of_birth, nationalities, country,
			city_id, verification_status, approval_status)
		SELECT id, $2, 'Khan', $3, $4, '{PK}', 'PK', $5::uuid, 'verified', 'approved' FROM accounts WHERE email = $1`,
		email(name), name, gender, time.Now().UTC().AddDate(-26, -1, 0), a.option(t, "city", "Lahore"))
	return token
}

// change sets columns of one candidate, written as SQL.
func (a *app) change(t *testing.T, name, columns string, args ...any) {
	t.Helper()
	a.exec(t, "UPDATE candidates SET "+columns+" WHERE first_name = '"+name+"'", args...)
}

// option returns the ID of one of the starting options. Where a name is used on both
// levels, it is the first level.
func (a *app) option(t *testing.T, list, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM options WHERE list = $1 AND name = $2 ORDER BY parent_id NULLS FIRST LIMIT 1", list, name)
}

// represent signs up a verified representative of a candidate.
func (a *app) represent(t *testing.T, name, candidate, role string, permissions ...string) string {
	t.Helper()
	token := a.signUp(t, name, "representative")
	a.exec(t, `INSERT INTO representatives (account_id, first_name, verification_status)
		SELECT id, $2, 'verified' FROM accounts WHERE email = $1`, email(name), name)
	a.exec(t, `INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
		SELECT candidates.id, accounts.id, 'father', $3, $4 FROM candidates, accounts
		WHERE candidates.first_name = $2 AND accounts.email = $1`, email(name), candidate, role, permissions)
	return token
}

func (a *app) search(token, body string) *httptest.ResponseRecorder {
	return a.send("POST", searchURL, token, body)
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

type card struct {
	ID, FirstName, City string
	Photo               *struct {
		URL     string
		Blurred bool
	}
}

type result struct {
	Blurred *bool
	Data    []card
	Meta    struct{ Page, PageSize, Total int }
}

func (r result) names() []string {
	names := []string{}
	for _, one := range r.Data {
		names = append(names, one.FirstName)
	}
	return names
}

// find searches and expects that to work.
func (a *app) find(t *testing.T, token, body string) result {
	t.Helper()
	res := a.search(token, body)
	var found result
	if err := json.Unmarshal(res.Body.Bytes(), &found); err != nil || res.Code != http.StatusOK || found.Data == nil ||
		found.Blurred == nil || *found.Blurred {
		t.Fatalf("%s: expected 200 and normal cards, got %d %s", body, res.Code, res.Body)
	}
	return found
}

// expectFound checks who is found, in this order.
func (a *app) expectFound(t *testing.T, token, body string, want ...string) {
	t.Helper()
	found := a.find(t, token, body)
	if got := found.names(); !slices.Equal(got, want) || found.Meta.Total != len(want) {
		t.Errorf("%s: expected %v, got %v and a total of %d", body, want, got, found.Meta.Total)
	}
}

// expect checks the status and the whole body of an answer.
func expect(t *testing.T, res *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != body {
		t.Errorf("expected %d %s, got %d %s", status, body, res.Code, got)
	}
}

// expectFieldError checks that one field was refused with this message.
func expectFieldError(t *testing.T, res *httptest.ResponseRecorder, field, message string) {
	t.Helper()
	expect(t, res, http.StatusBadRequest, `{"errors":[{"field":"`+field+`","message":"`+message+
		`"}],"message":"Please check the details you entered.","statusCode":400}`)
}

func TestSearchFindsDiscoverablePeopleOfTheOtherGenderNewestFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Sara", "female")
	a.candidate(t, "Expired", "female")
	a.change(t, "Expired", "verification_status = 'expired'")
	a.candidate(t, "Waiting", "female")
	a.change(t, "Waiting", "approval_status = 'pending'")
	a.candidate(t, "Deleted", "female")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'deleted@example.com'")

	for _, body := range []string{`{}`, `{"filters":[],"page":1}`, `{"filters":null,"page":null}`} {
		a.expectFound(t, ali, body, "Sara", "Hafsa")
	}
	a.expectFound(t, hafsa, `{}`, "Bilal", "Ali")
}

func TestEveryoneIsOnExactlyOnePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	// 44 more, made at the same moment, so only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO accounts (email) SELECT 'woman' || n || '@example.com' FROM generate_series(1, 44) AS n`)
	a.exec(t, `INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, email, 'female', '2000-01-01', 'verified', 'approved' FROM accounts WHERE email LIKE 'woman%'`)

	seen := map[string]bool{}
	for i, size := range []int{20, 20, 5, 0} {
		found := a.find(t, ali, `{"page":`+string(rune('1'+i))+`}`)
		if len(found.Data) != size || found.Meta.Page != i+1 || found.Meta.PageSize != 20 || found.Meta.Total != 45 {
			t.Errorf("page %d: expected %d of 45 cards, got %d and %+v", i+1, size, len(found.Data), found.Meta)
		}
		for _, one := range found.Data {
			if seen[one.ID] {
				t.Errorf("page %d: %s was on an earlier page", i+1, one.ID)
			}
			seen[one.ID] = true
		}
	}
	for _, page := range []string{"0", "-1"} {
		expectFieldError(t, a.search(ali, `{"page":`+page+`}`), "page", "Please enter a valid page.")
	}
}

func TestARepresentativeSearchesForTheirCandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse", "shortlist")
	a.expectFound(t, farhan, `{}`, "Hafsa")

	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expect(t, a.search(wali, `{}`), http.StatusForbidden, noPermission)
	a.exec(t, "UPDATE representative_links SET permissions = '{edit_profile}' WHERE role = 'assistant'")
	expect(t, a.search(farhan, `{}`), http.StatusForbidden, noPermission)
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	expect(t, a.search(farhan, `{}`), http.StatusConflict, `{"errors":[],"message":"There is no profile yet.","statusCode":409}`)
}

func TestOnlyVerifiedUsersSeeNormalCards(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	expect(t, a.search("", `{}`), http.StatusUnauthorized, `{"errors":[],"message":"Please log in again.","statusCode":401}`)

	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, a.search(ali, `{}`), http.StatusOK, `{"blurred":true,"data":[],"meta":{"page":1,"pageSize":20,"total":0}}`)
	// His own profile may still wait for a moderator: that is a separate step.
	a.change(t, "Ali", "verification_status = 'verified', approval_status = 'draft'")
	a.expectFound(t, ali, `{}`)
}
