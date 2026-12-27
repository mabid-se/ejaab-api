package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	listsURL   = "/api/v1/admin/option-lists/"
	optionURL  = "/api/v1/admin/options/"
	badName    = "Please enter a name of up to 80 characters."
	badParent  = "Please choose where this option belongs."
	nameExists = "This option already exists."

	badCountryCode = "Please enter a two-letter country code, such as PK."
	badPosition    = "Please enter a whole number from 0 to 10000."
)

// option is one option in an answer. Position and Hidden are nil for users.
type option struct {
	ID, Name string
	Position *int
	Hidden   *bool
	Children []option
}

// readList opens a list, for an admin or for a user, and returns its options.
func (a *api) readList(t *testing.T, url, token string) []option {
	t.Helper()
	res := a.call("GET", url, "Bearer "+token)
	var got struct{ Data []option }
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and options, got %d %s", res.Code, res.Body)
	}
	return got.Data
}

// find returns the option at this place, such as "IT", "Data analyst". It is nil
// if there is none.
func find(options []option, names ...string) *option {
	for i := range options {
		if options[i].Name != names[0] {
			continue
		}
		if len(names) == 1 {
			return &options[i]
		}
		return find(options[i].Children, names[1:]...)
	}
	return nil
}

// optionID returns the ID of an option that must exist.
func (a *api) optionID(t *testing.T, token, list string, names ...string) string {
	t.Helper()
	found := find(a.readList(t, listsURL+list, token), names...)
	if found == nil {
		t.Fatalf("there is no %v in %s", names, list)
	}
	return found.ID
}

// addOption sends a new option as JSON.
func (a *api) addOption(token, list, body string) *httptest.ResponseRecorder {
	return a.send("POST", listsURL+list+"/options", "Bearer "+token, body)
}

func (a *api) changeOption(token, id, body string) *httptest.ResponseRecorder {
	return a.send("PATCH", optionURL+id, "Bearer "+token, body)
}

// expectOption checks an answer with one option and returns it.
func expectOption(t *testing.T, res *httptest.ResponseRecorder, status int, name string, position int, hidden bool) option {
	t.Helper()
	var got option
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != status {
		t.Fatalf("expected %d and an option, got %d %s", status, res.Code, res.Body)
	}
	if got.ID == "" || got.Name != name || got.Position == nil || *got.Position != position ||
		got.Hidden == nil || *got.Hidden != hidden || got.Children == nil {
		t.Errorf("expected %s, position %d, hidden %v, got %s", name, position, hidden, res.Body)
	}
	return got
}

// logInUser signs up a user of the app and returns their token.
func (a *api) logInUser(t *testing.T, email string) string {
	t.Helper()
	res := a.post(userLoginURL, "email", email, "code", a.ask(t, userCodeURL, email))
	var got struct{ AccessToken string }
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.AccessToken == "" {
		t.Fatalf("expected an app token, got %d %s", res.Code, res.Body)
	}
	return got.AccessToken
}

func TestAUserSeesAnAddedOptionAtOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana, hafsa := a.logIn(t, "sana@example.com"), a.logInUser(t, "hafsa@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	expectOption(t, a.addOption(sana, "profession", `{"name":" Data analyst ","parentId":"`+it+`"}`), http.StatusCreated, "Data analyst", 100, false)
	expectOption(t, a.addOption(sana, "profession", `{"name":"Astronomy","parentId":null,"position":5}`), http.StatusCreated, "Astronomy", 5, false)
	expectOption(t, a.addOption(sana, "city", `{"name":"GB"}`), http.StatusCreated, "GB", 100, false)

	got := a.readList(t, userListURL+"profession", hafsa)
	if find(got, "IT", "Data analyst") == nil {
		t.Error("the user doesn't see the new role")
	}
	if got[0].Name != "Astronomy" {
		t.Errorf("expected the lowest position first, got %s", got[0].Name)
	}
}

func TestARenamedOptionStaysTheSameOption(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana, hafsa := a.logIn(t, "sana@example.com"), a.logInUser(t, "hafsa@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	got := expectOption(t, a.changeOption(sana, it, `{"name":"Technology"}`), http.StatusOK, "Technology", 100, false)

	// Profiles keep the ID, so with the same ID they show the new name.
	if got.ID != it || find(got.Children, "Software engineer") == nil {
		t.Errorf("expected the same option with its roles, got %+v", got)
	}
	list := a.readList(t, userListURL+"profession", hafsa)
	if renamed := find(list, "Technology"); renamed == nil || renamed.ID != it || find(list, "IT") != nil {
		t.Errorf("expected only the new name with the same ID, got %+v", renamed)
	}
	// Only the capitals change, so the name is not "already used".
	expectOption(t, a.changeOption(sana, it, `{"name":"TECHNOLOGY"}`), http.StatusOK, "TECHNOLOGY", 100, false)
}

func TestAHiddenOptionCanBeShownAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana, hafsa := a.logIn(t, "sana@example.com"), a.logInUser(t, "hafsa@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	expectOption(t, a.changeOption(sana, it, `{"hidden":true}`), http.StatusOK, "IT", 100, true)

	if find(a.readList(t, userListURL+"profession", hafsa), "IT") != nil {
		t.Error("the user still sees the hidden option")
	}
	hidden := find(a.readList(t, listsURL+"profession", sana), "IT")
	if hidden == nil || hidden.ID != it || !*hidden.Hidden || len(hidden.Children) == 0 {
		t.Fatalf("expected the admin to see the hidden option with its roles, got %+v", hidden)
	}

	expectOption(t, a.changeOption(sana, it, `{"hidden":false}`), http.StatusOK, "IT", 100, false)
	if find(a.readList(t, userListURL+"profession", hafsa), "IT", "Software engineer") == nil {
		t.Error("the user doesn't see the option that is shown again")
	}
}

func TestABadOptionNameIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")
	it := a.optionID(t, sana, "profession", "IT")
	urdu := a.optionID(t, sana, "language", "Urdu")
	pk := a.optionID(t, sana, "city", "PK")

	for _, name := range []string{``, `  `, strings.Repeat("ü", 81), `a\u0000b`} {
		expectError(t, a.addOption(sana, "profession", `{"name":"`+name+`"}`), http.StatusBadRequest, "name", badName)
		expectError(t, a.changeOption(sana, it, `{"name":"`+name+`"}`), http.StatusBadRequest, "name", badName)
	}
	expectError(t, a.addOption(sana, "profession", `{}`), http.StatusBadRequest, "name", badName)

	// Already used in the same place, also with other capitals.
	expectError(t, a.addOption(sana, "profession", `{"name":"it"}`), http.StatusConflict, "", nameExists)
	expectError(t, a.addOption(sana, "profession", `{"name":"SOFTWARE engineer","parentId":"`+it+`"}`), http.StatusConflict, "", nameExists)
	expectError(t, a.changeOption(sana, urdu, `{"name":"punjabi"}`), http.StatusConflict, "", nameExists)

	// The first level of the cities is a country code.
	for _, name := range []string{"Pakistan", "gb", "G1"} {
		expectError(t, a.addOption(sana, "city", `{"name":"`+name+`"}`), http.StatusBadRequest, "name", badCountryCode)
		expectError(t, a.changeOption(sana, pk, `{"name":"`+name+`"}`), http.StatusBadRequest, "name", badCountryCode)
	}

	if got := a.readLog(t, sana, ""); len(got.Data) != 0 {
		t.Errorf("expected an empty log, got %+v", got.Data)
	}
	// The same name in another place is fine, and so are exactly 80 characters.
	expectOption(t, a.addOption(sana, "profession", `{"name":"IT","parentId":"`+it+`"}`), http.StatusCreated, "IT", 100, false)
	long := strings.Repeat("ü", 80)
	expectOption(t, a.addOption(sana, "language", `{"name":"`+long+`"}`), http.StatusCreated, long, 100, false)
}

func TestAnOptionInTheWrongPlaceIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")

	for _, c := range []struct{ name, list, parent string }{
		{"under a second level", "profession", a.optionID(t, sana, "profession", "IT", "Software engineer")},
		{"under another list", "profession", a.optionID(t, sana, "field_of_study", "Engineering")},
		{"a second level in a one-level list", "language", a.optionID(t, sana, "language", "Urdu")},
		{"under nothing that exists", "profession", "11111111-1111-4111-8111-111111111111"},
		{"not an ID", "profession", "IT"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, a.addOption(sana, c.list, `{"name":"New","parentId":"`+c.parent+`"}`), http.StatusBadRequest, "parentId", badParent)
		})
	}
	if n := a.count(t, "SELECT count(*) FROM options WHERE name = 'New'"); n != 0 {
		t.Errorf("expected nothing to be saved, got %d options", n)
	}
}

func TestABadPositionIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	for _, position := range []string{"-1", "10001"} {
		expectError(t, a.addOption(sana, "profession", `{"name":"New","position":`+position+`}`), http.StatusBadRequest, "position", badPosition)
		expectError(t, a.changeOption(sana, it, `{"position":`+position+`}`), http.StatusBadRequest, "position", badPosition)
	}
	expectOption(t, a.changeOption(sana, it, `{"position":0}`), http.StatusOK, "IT", 0, false)
	expectOption(t, a.changeOption(sana, it, `{"position":10000}`), http.StatusOK, "IT", 10000, false)
}

func TestEveryChangeToAnOptionIsInTheAuditLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	added := expectOption(t, a.addOption(sana, "profession", `{"name":"Data analyst","parentId":"`+it+`"}`), http.StatusCreated, "Data analyst", 100, false)
	expectOption(t, a.addOption(sana, "language", `{"name":"Latin"}`), http.StatusCreated, "Latin", 100, false)
	a.changeOption(sana, added.ID, `{"name":"Analyst"}`)
	a.changeOption(sana, added.ID, `{"position":7}`)
	a.changeOption(sana, added.ID, `{"hidden":true}`)
	a.changeOption(sana, added.ID, `{"hidden":false}`)
	// These two change nothing.
	expectOption(t, a.changeOption(sana, added.ID, `{"name":"Analyst","position":7,"hidden":false}`), http.StatusOK, "Analyst", 7, false)
	expectOption(t, a.changeOption(sana, added.ID, `{}`), http.StatusOK, "Analyst", 7, false)

	got := a.readLog(t, sana, "?action=option_changed").Data // the newest first
	if len(got) != 4 {
		t.Fatalf("expected 4 changes, got %+v", got)
	}
	expectEntry(t, got[3], "sana@example.com", "option_changed", "profession: IT > Data analyst", "Data analyst, position 100, shown", "Analyst, position 100, shown")
	expectEntry(t, got[2], "sana@example.com", "option_changed", "profession: IT > Analyst", "Analyst, position 100, shown", "Analyst, position 7, shown")
	expectEntry(t, got[1], "sana@example.com", "option_changed", "profession: IT > Analyst", "Analyst, position 7, shown", "Analyst, position 7, hidden")
	expectEntry(t, got[0], "sana@example.com", "option_changed", "profession: IT > Analyst", "Analyst, position 7, hidden", "Analyst, position 7, shown")
	got = a.readLog(t, sana, "?action=option_added").Data
	if len(got) != 2 {
		t.Fatalf("expected 2 added options, got %+v", got)
	}
	expectEntry(t, got[1], "sana@example.com", "option_added", "profession: IT > Data analyst", "", "Data analyst, position 100, shown")
	expectEntry(t, got[0], "sana@example.com", "option_added", "language: Latin", "", "Latin, position 100, shown")
}

func TestTwoChangesToAnOptionAtTheSameMomentAreBothKept(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")
	it := a.optionID(t, sana, "profession", "IT")

	for range 20 { // the requests must overlap, so one try could miss a mistake
		a.exec(t, "DELETE FROM audit_log")
		a.exec(t, "UPDATE options SET name = 'IT', position = 100 WHERE id = $1", it)

		var group sync.WaitGroup
		for _, body := range []string{`{"name":"Technology"}`, `{"position":7}`} {
			group.Go(func() {
				if res := a.changeOption(sana, it, body); res.Code != http.StatusOK {
					t.Errorf("expected 200, got %d %s", res.Code, res.Body)
				}
			})
		}
		group.Wait()

		got := a.readLog(t, sana, "").Data // the newest first
		if len(got) != 2 || *got[0].OldValue != *got[1].NewValue || *got[0].NewValue != "Technology, position 7, shown" {
			t.Fatalf("expected one change after the other, got %+v", got)
		}
	}
}

func TestAnOptionThatCannotBeSavedInTheLogDoesNotChange(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")
	it := a.optionID(t, sana, "profession", "IT")
	a.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'refused by the test'; END $$`)
	a.exec(t, "CREATE TRIGGER refuse BEFORE INSERT ON audit_log FOR EACH STATEMENT EXECUTE FUNCTION refuse()")

	const failed = "Something went wrong. Please try again."
	expectError(t, a.changeOption(sana, it, `{"name":"Technology"}`), http.StatusInternalServerError, "", failed)
	expectError(t, a.addOption(sana, "profession", `{"name":"Technology"}`), http.StatusInternalServerError, "", failed)

	list := a.readList(t, listsURL+"profession", sana)
	if find(list, "IT") == nil || find(list, "Technology") != nil {
		t.Error("a change was saved without an entry in the log")
	}
}

func TestAnUnknownListOrOptionIsNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sana := a.logIn(t, "sana@example.com")

	expectError(t, a.call("GET", listsURL+"sect", "Bearer "+sana), http.StatusNotFound, "", "Not found.")
	expectError(t, a.addOption(sana, "sect", `{"name":"New"}`), http.StatusNotFound, "", "Not found.")
	expectError(t, a.changeOption(sana, "11111111-1111-4111-8111-111111111111", `{"hidden":true}`), http.StatusNotFound, "", "Not found.")
	expectError(t, a.changeOption(sana, "IT", `{"hidden":true}`), http.StatusNotFound, "", "Not found.")
}

func TestOnlySuperAdminsAndAdminsManageOptions(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana, omar := a.logIn(t, "sana@example.com"), a.logIn(t, "omar@example.com")
	it := a.optionID(t, sana, "profession", "IT")
	callAll := func(authorization string) []*httptest.ResponseRecorder {
		return []*httptest.ResponseRecorder{
			a.call("GET", listsURL+"profession", authorization),
			a.send("POST", listsURL+"profession/options", authorization, `{"name":"New"}`),
			a.send("PATCH", optionURL+it, authorization, `{"name":"Technology"}`),
		}
	}

	for _, role := range []string{"senior_moderator", "moderator", "verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		for _, res := range callAll("Bearer " + omar) {
			expectError(t, res, http.StatusForbidden, "", notAllowed)
		}
	}
	for _, token := range []string{"", "Bearer " + a.logInUser(t, "hafsa@example.com")} {
		for _, res := range callAll(token) {
			expectError(t, res, http.StatusUnauthorized, "", logInAgain)
		}
	}
	list := a.readList(t, listsURL+"profession", sana)
	if find(list, "IT") == nil || find(list, "New") != nil {
		t.Error("somebody without the permission changed the list")
	}

	a.exec(t, "UPDATE admin_users SET role = 'admin' WHERE email = 'omar@example.com'")
	answers := callAll("Bearer " + omar)
	for i, status := range []int{http.StatusOK, http.StatusCreated, http.StatusOK} {
		if answers[i].Code != status {
			t.Errorf("expected %d for an admin, got %d %s", status, answers[i].Code, answers[i].Body)
		}
	}
}
