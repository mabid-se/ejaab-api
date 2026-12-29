package admin

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	usersURL = "/api/v1/admin/users"

	userNotFound   = "User not found."
	searchTooShort = "Please enter at least 3 characters."
)

// newUserAPI is newAPI with Nadia, who is a Support user. It returns her Authorization
// header.
func newUserAPI(t *testing.T) (*api, string) {
	t.Helper()
	a := newAPI(t)
	a.addAdmins(t, "nadia", "support")
	return a, "Bearer " + a.logIn(t, "nadia@example.com")
}

// userPage is the answer of a search.
type userPage struct {
	Data []struct {
		ID, Email                 string
		Type, FirstName, LastName *string // nil when the answer says null
		State                     string
	}
	Meta struct{ Page, PageSize, Total int }
}

// search finds users. more is the rest of the address, such as "&page=2".
func (a *api) search(t *testing.T, admin, text, more string) userPage {
	t.Helper()
	res := a.call("GET", usersURL+"?search="+url.QueryEscape(text)+more, admin)
	var got userPage
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK || got.Data == nil {
		t.Fatalf("expected 200 and a list for %q, got %d %s", text, res.Code, res.Body)
	}
	return got
}

// expectFound checks who a search finds, in this order. want has the part of each email
// before the @, with a space between them.
func (a *api) expectFound(t *testing.T, admin, text, want string) {
	t.Helper()
	got := a.search(t, admin, text, "")
	names := []string{}
	for _, user := range got.Data {
		name, _, _ := strings.Cut(user.Email, "@")
		names = append(names, name)
	}
	if found := strings.Join(names, " "); found != want || got.Meta.Total != len(names) {
		t.Errorf("search %q: expected %q, got %q and a total of %d", text, want, found, got.Meta.Total)
	}
}

func (a *api) accountOf(t *testing.T, name string) string {
	t.Helper()
	return a.text(t, "SELECT id::text FROM accounts WHERE email = lower($1) || '@example.com'", name)
}

func TestSupportFindsAUserByEmail(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Hafsa")
	a.submitCandidate(t, "Ayesha")

	expectJSON(t, a.call("GET", usersURL+"?search=hafsa@example.com", nadia), http.StatusOK,
		`{"data":[{"email":"hafsa@example.com","firstName":"Hafsa","id":"`+a.accountOf(t, "Hafsa")+
			`","lastName":"Khan","state":"active","type":"candidate"}],"meta":{"page":1,"pageSize":50,"total":1}}`)
}

func TestAUserIsFoundByPartOfTheirNameOrEmail(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	for name, joined := range map[string]string{"Hafsa": "2026-12-01", "Ayesha": "2026-12-03", "Ali": "2026-12-02"} {
		a.submitCandidate(t, name)
		a.exec(t, "UPDATE accounts SET created_at = $2::text::timestamptz WHERE email = lower($1) || '@example.com'", name, joined)
	}
	a.submitRepresentative(t, "Farhan", "")
	a.exec(t, "UPDATE accounts SET created_at = '2026-12-04' WHERE email = 'farhan@example.com'")
	a.exec(t, "UPDATE candidates SET last_name = NULL WHERE first_name = 'Ali'")
	a.exec(t, "INSERT INTO accounts (email, created_at) VALUES ('new@example.com', '2026-12-05')") // no type or name yet

	for _, c := range []struct{ search, want string }{
		{"example.com", "new farhan ayesha ali hafsa"}, // the newest first
		{"Khan", "ayesha hafsa"},
		{"kHA", "ayesha hafsa"},
		{"HAFSA@Example", "hafsa"},
		{"hafsa khan", "hafsa"},
		{"fsa Kh", "hafsa"},
		{"  Hafsa   Khan ", "hafsa"},
		{"Ali", "ali"},
		{"Farhan Ahmed", "farhan"},
		{"Khan Hafsa", ""},
		{"nobody", ""},
	} {
		a.expectFound(t, nadia, c.search, c.want)
	}
	if found := a.search(t, nadia, "new@", "").Data[0]; found.Type != nil || found.FirstName != nil || found.LastName != nil {
		t.Errorf("expected no type and no name, got %+v", found)
	}
}

func TestAUserIsFoundByAnID(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	hafsa := a.candidateOf(t, a.submitCandidate(t, "Hafsa"))
	a.submitCandidate(t, "Ayesha")
	a.submitRepresentative(t, "Farhan", hafsa)

	a.expectFound(t, nadia, hafsa, "hafsa")
	a.expectFound(t, nadia, strings.ToUpper(hafsa), "hafsa")
	a.expectFound(t, nadia, a.accountOf(t, "Hafsa"), "hafsa")
	a.expectFound(t, nadia, a.accountOf(t, "Farhan"), "farhan")
	a.expectFound(t, nadia, hafsa[:8], "") // only a whole ID
	a.expectFound(t, nadia, "00000000-0000-4000-8000-000000000000", "")
}

func TestASearchHas50UsersOnAPage(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.exec(t, `INSERT INTO accounts (email, created_at)
		SELECT 'user' || n || '@example.com', '2026-12-01'::timestamptz + n * interval '1 minute' FROM generate_series(1, 51) AS n`)

	first, second := a.search(t, nadia, "user", ""), a.search(t, nadia, "user", "&page=2")
	if len(first.Data) != 50 || first.Data[0].Email != "user51@example.com" || first.Meta.Total != 51 || first.Meta.PageSize != 50 {
		t.Errorf("wrong first page: %d users, %+v", len(first.Data), first.Meta)
	}
	if len(second.Data) != 1 || second.Data[0].Email != "user1@example.com" || second.Meta.Total != 51 || second.Meta.Page != 2 {
		t.Errorf("wrong second page: %+v", second)
	}
	if third := a.search(t, nadia, "user", "&page=3"); len(third.Data) != 0 || third.Meta.Total != 51 {
		t.Errorf("wrong third page: %+v", third)
	}
	expectError(t, a.call("GET", usersURL+"?search=user&page=0", nadia), http.StatusBadRequest, "page", "Please enter a page number from 1.")
}

func TestADeletedAccountIsStillFound(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Hafsa")
	a.exec(t, "UPDATE accounts SET deleted_at = now()")

	if got := a.search(t, nadia, "hafsa", ""); len(got.Data) != 1 || got.Data[0].State != "deleted" {
		t.Errorf("expected Hafsa as deleted, got %+v", got)
	}
}

func TestAShortSearchIsRefused(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Hafsa")
	a.exec(t, "UPDATE candidates SET first_name = 'علی'") // 3 letters, but 6 bytes

	for _, text := range []string{"", "ha", "  ha  ", "h   ", "عل", "%00%00%00", "%FF%FF%FF", "ha%00"} {
		text = strings.ReplaceAll(text, " ", "+")
		expectError(t, a.call("GET", usersURL+"?search="+text, nadia), http.StatusBadRequest, "search", searchTooShort)
	}
	expectError(t, a.call("GET", usersURL, nadia), http.StatusBadRequest, "search", searchTooShort)
	a.expectFound(t, nadia, "علی", "hafsa")
	a.expectFound(t, nadia, "haf", "hafsa")
}

func TestPercentAndUnderscoreAreNormalCharactersInASearch(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Hafsa")
	a.submitCandidate(t, "Ayesha")
	a.exec(t, `UPDATE candidates SET first_name = '100%_\a' WHERE first_name = 'Ayesha'`)

	for search, want := range map[string]string{"%%%": "", "___": "", "h%a": "", "haf_a": "", `\\\`: "", "00%": "ayesha", `%_\`: "ayesha"} {
		a.expectFound(t, nadia, search, want)
	}
}

func TestSupportOpensACandidate(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	ali := a.candidateOf(t, a.submitCandidate(t, "Ali"))
	account := a.accountOf(t, "Ali")
	a.exec(t, "UPDATE accounts SET created_at = '2026-12-01T10:00:00Z' WHERE id = $1", account)
	for _, name := range []string{"Farhan", "Sara", "Old"} {
		a.submitRepresentative(t, name, ali)
	}
	a.exec(t, "UPDATE representative_links SET created_at = '2026-12-02' WHERE account_id = $1", a.accountOf(t, "Farhan"))
	a.exec(t, `UPDATE representative_links SET status = 'waiting', role = 'assistant', relationship = 'mother' WHERE account_id = $1`, a.accountOf(t, "Sara"))
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now() WHERE account_id = $1", a.accountOf(t, "Old"))
	// An invitation that nobody has accepted has no person to show.
	a.exec(t, `WITH invited AS (INSERT INTO representative_links (candidate_id, role, permissions, status)
			VALUES ($1, 'wali', '{read_conversations}', 'invited') RETURNING id, candidate_id)
		INSERT INTO links (kind, candidate_id, representative_link_id, token_hash, expires_at)
		SELECT 'representative', candidate_id, id, 'fake', now() + interval '1 day' FROM invited`, ali)

	// Exactly the fields of openapi.yaml: no date of birth, phone number, document or photo.
	want := func(age, city, verification, approval, discoverable string) string {
		return `{"candidate":{"age":` + age + `,"approvalStatus":"` + approval + `","city":` + city + `,"discoverable":` + discoverable +
			`,"gender":"female","id":"` + ali + `","representatives":[` +
			`{"accountId":"` + a.accountOf(t, "Farhan") + `","firstName":"Farhan","lastName":"Ahmed","relationship":"father","role":"full_manager","status":"active"},` +
			`{"accountId":"` + a.accountOf(t, "Sara") + `","firstName":"Sara","lastName":"Ahmed","relationship":"mother","role":"assistant","status":"waiting"}],` +
			`"verificationStatus":"` + verification + `"},"country":"PK","createdAt":"2026-12-01T10:00:00Z","email":"ali@example.com","firstName":"Ali",` +
			`"id":"` + account + `","lastName":"Khan","representative":null,"state":"active","type":"candidate"}`
	}
	// A birthday 30 years ago today, so the age doesn't depend on the day of the test.
	a.exec(t, "UPDATE candidates SET date_of_birth = (now() AT TIME ZONE 'UTC')::date - interval '30 years'")
	expectJSON(t, a.call("GET", usersURL+"/"+account, nadia), http.StatusOK, want("30", "null", "pending", "pending", "false"))

	a.exec(t, `UPDATE candidates SET verification_status = 'verified', approval_status = 'approved',
		city_id = (SELECT id FROM options WHERE list = 'city' AND name = 'Lahore')`)
	expectJSON(t, a.call("GET", usersURL+"/"+account, nadia), http.StatusOK, want("30", `"Lahore"`, "verified", "approved", "true"))
}

func TestSupportOpensARepresentative(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	ali := a.candidateOf(t, a.submitCandidate(t, "Ali"))
	a.submitRepresentative(t, "Farhan", ali)
	farhan, account := a.accountOf(t, "Farhan"), a.accountOf(t, "Ali")
	a.exec(t, "UPDATE accounts SET created_at = '2026-12-01T10:00:00Z' WHERE id = $1", farhan)
	want := func(candidate string) string {
		return `{"candidate":null,"country":"PK","createdAt":"2026-12-01T10:00:00Z","email":"farhan@example.com","firstName":"Farhan",` +
			`"id":"` + farhan + `","lastName":"Ahmed","representative":{"candidate":` + candidate + `,"verificationStatus":"pending"},` +
			`"state":"active","type":"representative"}`
	}
	managed := func(account string) string {
		return `{"accountId":` + account + `,"firstName":"Ali","id":"` + ali + `","relationship":"father","role":"full_manager"}`
	}
	open := func(candidate string) {
		t.Helper()
		expectJSON(t, a.call("GET", usersURL+"/"+farhan, nadia), http.StatusOK, want(candidate))
	}

	open(managed(`"` + account + `"`))
	a.exec(t, "UPDATE candidates SET account_id = NULL") // a draft: Ali has not joined yet
	open(managed("null"))
	a.exec(t, "UPDATE representative_links SET status = 'waiting'") // he may not manage it yet
	open("null")
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	open("null")
}

func TestSupportOpensAnAccountWithoutDetails(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.exec(t, "INSERT INTO accounts (email, created_at, deleted_at) VALUES ('new@example.com', '2026-12-01T10:00:00Z', now())")
	id := a.accountOf(t, "new")

	expectJSON(t, a.call("GET", usersURL+"/"+id, nadia), http.StatusOK,
		`{"candidate":null,"country":null,"createdAt":"2026-12-01T10:00:00Z","email":"new@example.com","firstName":null,"id":"`+id+
			`","lastName":null,"representative":null,"state":"deleted","type":null}`)
}

func TestEveryOpenedUserIsInTheAuditLog(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Ali")
	id := a.accountOf(t, "Ali")
	a.search(t, nadia, "Ali", "") // a search is not recorded

	if res := a.call("GET", usersURL+"/"+id, nadia); res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}

	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=user_viewed")
	if len(log.Data) != 1 {
		t.Fatalf("expected one view in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "nadia@example.com", "user_viewed", id, "", "")
	if n := a.count(t, "SELECT count(*) FROM audit_log WHERE action <> 'logged_in'"); n != 1 {
		t.Errorf("expected only the view in the audit log, got %d entries", n)
	}
}

func TestNobodySeesAUserWhenTheViewCannotBeRecorded(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Ali")
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away")

	expectError(t, a.call("GET", usersURL+"/"+a.accountOf(t, "Ali"), nadia), http.StatusInternalServerError, "", somethingWrong)
}

func TestAnUnknownUserIsNotFound(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	candidate := a.candidateOf(t, a.submitCandidate(t, "Ali"))

	for _, id := range []string{"00000000-0000-4000-8000-000000000000", "ali", candidate} { // the address needs the account
		expectError(t, a.call("GET", usersURL+"/"+id, nadia), http.StatusNotFound, "", userNotFound)
	}
	if n := a.count(t, "SELECT count(*) FROM audit_log WHERE action = 'user_viewed'"); n != 0 {
		t.Errorf("expected nothing in the audit log, got %d", n)
	}
}

func TestEveryRoleCanLookUpUsersButNobodyElse(t *testing.T) {
	t.Parallel()
	a, nadia := newUserAPI(t)
	a.submitCandidate(t, "Hafsa")
	user := a.logInUser(t, "ali@example.com")
	list, one := usersURL+"?search=hafsa", usersURL+"/"+a.accountOf(t, "Hafsa")

	for _, role := range allRoles {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'nadia@example.com'", role)
		for _, url := range []string{list, one} {
			if res := a.call("GET", url, nadia); res.Code != http.StatusOK {
				t.Errorf("%s: expected 200 for %s, got %d %s", role, url, res.Code, res.Body)
			}
		}
	}
	for _, authorization := range []string{"", "Bearer wrong", user, "Bearer " + user} {
		for _, url := range []string{list, one} {
			expectError(t, a.call("GET", url, authorization), http.StatusUnauthorized, "", logInAgain)
		}
	}
}

func TestAFailedLookupIsReportedWithoutPrivateData(t *testing.T) {
	a, nadia := newUserAPI(t) // not parallel, because it replaces the log of the whole program
	a.submitCandidate(t, "Hafsa")
	one := usersURL + "/" + a.accountOf(t, "Hafsa")
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	a.search(t, nadia, "Hafsa", "")
	a.exec(t, "ALTER TABLE representatives RENAME TO gone")

	expectError(t, a.call("GET", usersURL+"?search=hafsa", nadia), http.StatusInternalServerError, "", somethingWrong)
	expectError(t, a.call("GET", one, nadia), http.StatusInternalServerError, "", somethingWrong)
	if text := log.String(); text == "" || strings.Contains(strings.ToLower(text), "hafsa") {
		t.Errorf("expected errors without a name, got %s", text)
	}
}
