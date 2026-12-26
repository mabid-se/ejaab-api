package admin

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const auditURL = "/api/v1/admin/audit-log"

// entry is one line of the audit log. A pointer is nil when the answer says null.
type entry struct {
	ID                         string
	CreatedAt                  time.Time
	Admin                      struct{ ID, Email string }
	Action                     string
	Target, OldValue, NewValue *string
}

// auditPage is the whole answer of the audit log.
type auditPage struct {
	Data []entry
	Meta struct{ Page, PageSize, Total int }
}

// readLog opens the audit log with these filters, such as "?page=2".
func (a *api) readLog(t *testing.T, token, filters string) auditPage {
	t.Helper()
	res := a.call("GET", auditURL+filters, "Bearer "+token)
	var got auditPage
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and entries, got %d %s", res.Code, res.Body)
	}
	return got
}

// expectEntry checks everything except the ID and the time. "" means null.
func expectEntry(t *testing.T, got entry, email, action, target, oldValue, newValue string) {
	t.Helper()
	same := func(got *string, want string) bool {
		if got == nil {
			return want == ""
		}
		return want != "" && *got == want
	}
	if got.Admin.Email != email || got.Action != action || !same(got.Target, target) ||
		!same(got.OldValue, oldValue) || !same(got.NewValue, newValue) {
		text, _ := json.Marshal(got)
		t.Errorf("expected %s %s %q %q %q, got %s", email, action, target, oldValue, newValue, text)
	}
}

func TestEveryChangeToAnAdminIsInTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	start := time.Now()

	a.send("POST", adminsURL, "Bearer "+token, `{"email":"omar@example.com","role":"moderator"}`)
	url := adminsURL + "/" + a.idOf(t, "omar@example.com")
	a.send("PATCH", url, "Bearer "+token, `{"role":"support"}`)
	a.send("PATCH", url, "Bearer "+token, `{"role":"support"}`) // the same role again changes nothing
	a.call("DELETE", url, "Bearer "+token)

	got := a.readLog(t, token, "")
	if len(got.Data) != 3 || got.Meta.Total != 3 {
		t.Fatalf("expected 3 entries, got %+v", got)
	}
	expectEntry(t, got.Data[0], "sana@example.com", "admin_removed", "omar@example.com", "support", "")
	expectEntry(t, got.Data[1], "sana@example.com", "admin_role_changed", "omar@example.com", "moderator", "support")
	expectEntry(t, got.Data[2], "sana@example.com", "admin_added", "omar@example.com", "", "moderator")
	for _, one := range got.Data {
		if one.ID == "" || one.Admin.ID != a.idOf(t, "sana@example.com") {
			t.Errorf("expected an ID and Sana's ID, got %+v", one)
		}
		// A minute of room, because the database has its own clock.
		if one.CreatedAt.Before(start.Add(-time.Minute)) || one.CreatedAt.After(time.Now().Add(time.Minute)) {
			t.Errorf("expected the time of the change, got %v", one.CreatedAt)
		}
	}
}

func TestOnlySuperAdminsAndAdminsSeeTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")

	for _, role := range []string{"super_admin", "admin"} {
		a.exec(t, "UPDATE admin_users SET role = $1", role)
		a.readLog(t, token, "")
	}
	for _, role := range []string{"senior_moderator", "moderator", "verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1", role)
		expectError(t, a.call("GET", auditURL, "Bearer "+token), http.StatusForbidden, "", notAllowed)
	}
	expectError(t, a.call("GET", auditURL, ""), http.StatusUnauthorized, "", logInAgain)
}

func TestAFinishedLoginIsInTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	first := a.enterCodeFor(t, "omar@example.com")
	res := a.post(appCodeURL, "loginToken", first.LoginToken, "code", wrong(phone(t, first.Setup.Key, 0)))
	expectError(t, res, http.StatusBadRequest, "code", badAppCode)
	sana := a.logIn(t, "sana@example.com") // straight in the database, so not in the log
	if got := a.readLog(t, sana, ""); len(got.Data) != 0 {
		t.Fatalf("an unfinished login is in the log: %+v", got)
	}

	a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))

	got := a.readLog(t, sana, "")
	if len(got.Data) != 1 {
		t.Fatalf("expected 1 entry, got %+v", got)
	}
	expectEntry(t, got.Data[0], "omar@example.com", "logged_in", "", "", "")
}

func TestTheLogShowsTheNewest50First(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	a.exec(t, `INSERT INTO audit_log (admin_id, action, target, created_at)
		SELECT id, 'admin_added', n::text, '2026-12-01T00:00:00Z'::timestamptz + n * interval '1 minute'
		FROM admin_users, generate_series(1, 60) AS n`)

	for filters, want := range map[string]struct {
		page, count int
		first, last string
	}{
		"":        {1, 50, "60", "11"},
		"?page=1": {1, 50, "60", "11"},
		"?page=2": {2, 10, "10", "1"},
		"?page=3": {3, 0, "", ""},
	} {
		got := a.readLog(t, token, filters)
		if got.Data == nil { // the app must receive [], never null
			t.Errorf("%q: expected a list, got null", filters)
		}
		if got.Meta.Page != want.page || got.Meta.PageSize != 50 || got.Meta.Total != 60 || len(got.Data) != want.count {
			t.Errorf("%q: expected page %d with %d of 60, got %d with %+v", filters, want.page, want.count, len(got.Data), got.Meta)
			continue
		}
		if want.count > 0 && (*got.Data[0].Target != want.first || *got.Data[want.count-1].Target != want.last) {
			t.Errorf("%q: expected %s to %s, got %s to %s", filters, want.first, want.last, *got.Data[0].Target, *got.Data[want.count-1].Target)
		}
	}
}

func TestTheLogCanBeFiltered(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	token := a.logIn(t, "sana@example.com")
	// The target is only a name for each entry, so the test can tell them apart.
	for _, one := range [][4]string{
		{"1", "sana", "logged_in", "2026-12-01T23:59:59.999999Z"},
		{"2", "sana", "admin_added", "2026-12-02T00:00:00Z"},
		{"3", "omar", "logged_in", "2026-12-02T12:00:00Z"},
		{"4", "sana", "logged_in", "2026-12-03T23:59:59.999999Z"},
		{"5", "omar", "logged_in", "2026-12-04T00:00:00Z"},
	} {
		a.exec(t, `INSERT INTO audit_log (admin_id, action, target, created_at)
			SELECT id, $1, $2, $3::text::timestamptz FROM admin_users WHERE email = $4`, one[2], one[0], one[3], one[1]+"@example.com")
	}
	sana, omar := a.idOf(t, "sana@example.com"), a.idOf(t, "omar@example.com")

	for filters, want := range map[string]string{
		"?adminId=" + omar:                       "53",
		"?action=logged_in":                      "5431",
		"?action=admin_removed":                  "",
		"?from=2026-12-02":                       "5432",
		"?to=2026-12-03":                         "4321",
		"?from=2026-12-02&to=2026-12-02":         "32",
		"?from=2026-12-03&to=2026-12-02":         "",
		"?adminId=" + sana + "&action=logged_in": "41",
		"?adminId=" + sana + "&action=logged_in&from=2026-12-02&to=2026-12-03": "4",
		"?adminId=00000000-0000-4000-8000-000000000000":                        "",
		"?page=&adminId=&action=&from=&to=":                                    "54321", // empty means no filter
	} {
		got := a.readLog(t, token, filters)
		targets := ""
		for _, one := range got.Data {
			targets += *one.Target
		}
		if targets != want || got.Meta.Total != len(want) {
			t.Errorf("%s: expected %q, got %q and total %d", filters, want, targets, got.Meta.Total)
		}
	}
}

func TestABadlyWrittenFilterIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")

	for filters, want := range map[string][2]string{
		"?page=0":              {"page", "Please enter a page number from 1."},
		"?page=-1":             {"page", "Please enter a page number from 1."},
		"?page=two":            {"page", "Please enter a page number from 1."},
		"?page=99999999999999": {"page", "Please enter a page number from 1."},
		"?adminId=omar":        {"adminId", "This admin ID is not valid."},
		"?action=banned":       {"action", "Please choose an action."},
		"?from=02-12-2026":     {"from", "Please enter a date such as 2026-12-31."},
		"?to=2026-02-30":       {"to", "Please enter a date such as 2026-12-31."},
	} {
		expectError(t, a.call("GET", auditURL+filters, "Bearer "+token), http.StatusBadRequest, want[0], want[1])
	}
}

func TestARefusedChangeIsNotInTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	token := a.logIn(t, "sana@example.com")
	sana, omar := "Bearer "+token, "Bearer "+a.logIn(t, "omar@example.com")
	omarURL, ownURL := adminsURL+"/"+a.idOf(t, "omar@example.com"), adminsURL+"/"+a.idOf(t, "sana@example.com")
	unknownURL := adminsURL + "/00000000-0000-4000-8000-000000000000"

	for _, res := range []*httptest.ResponseRecorder{
		a.send("POST", adminsURL, sana, `{"email":"omar@example.com","role":"support"}`), // already an admin
		a.send("PATCH", omarURL, sana, `{"role":"owner"}`),
		a.send("PATCH", unknownURL, sana, `{"role":"support"}`),
		a.call("DELETE", unknownURL, sana),
		a.send("PATCH", ownURL, sana, `{"role":"support"}`),
		a.call("DELETE", ownURL, sana),
		a.call("DELETE", ownURL, omar), // his role may not do this
	} {
		if res.Code < 400 {
			t.Errorf("expected a refusal, got %d %s", res.Code, res.Body)
		}
	}

	if got := a.readLog(t, token, ""); len(got.Data) != 0 {
		t.Errorf("expected an empty log, got %+v", got.Data)
	}
}

func TestNothingChangesWhenItCannotBeSavedInTheLog(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana := "Bearer " + a.logIn(t, "sana@example.com")
	omarURL := adminsURL + "/" + a.idOf(t, "omar@example.com")
	login := a.enterCodeFor(t, "omar@example.com")
	a.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'refused by the test'; END $$`)
	a.exec(t, "CREATE TRIGGER refuse BEFORE INSERT ON audit_log FOR EACH STATEMENT EXECUTE FUNCTION refuse()")

	for _, res := range []*httptest.ResponseRecorder{
		a.send("PATCH", omarURL, sana, `{"role":"support"}`),
		a.call("DELETE", omarURL, sana),
		a.send("POST", adminsURL, sana, `{"email":"hafsa@example.com","role":"support"}`),
		a.post(appCodeURL, "loginToken", login.LoginToken, "code", phone(t, login.Setup.Key, 0)),
	} {
		expectError(t, res, http.StatusInternalServerError, "", "Something went wrong. Please try again.")
	}

	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE deleted_at IS NULL"); n != 2 {
		t.Errorf("expected Sana and Omar, got %d admins", n)
	}
	if n := a.count(t, "SELECT count(*) FROM admin_users WHERE email = 'omar@example.com' AND role = 'moderator'"); n != 1 {
		t.Error("Omar's role changed")
	}
	if n := a.count(t, "SELECT count(*) FROM admin_sessions"); n != 1 {
		t.Errorf("expected only Sana's session, got %d", n)
	}
	for _, private := range []string{"sana", "omar", "hafsa"} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the server log", private)
		}
	}
}

func TestARemovedAdminsEntriesStayInTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	first := a.enterCodeFor(t, "omar@example.com")
	a.enterAppCode(t, first.LoginToken, phone(t, first.Setup.Key, 0))
	token, omarID := a.logIn(t, "sana@example.com"), a.idOf(t, "omar@example.com")

	a.call("DELETE", adminsURL+"/"+omarID, "Bearer "+token)

	got := a.readLog(t, token, "?adminId="+omarID)
	if len(got.Data) != 1 {
		t.Fatalf("expected Omar's login, got %+v", got.Data)
	}
	expectEntry(t, got.Data[0], "omar@example.com", "logged_in", "", "", "")
}

func TestAFailedLogReadIsReported(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away") // so only the log fails, not the login check

	expectError(t, a.call("GET", auditURL, "Bearer "+token), http.StatusInternalServerError, "", "Something went wrong. Please try again.")
}
