package profiles

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const testSecret = "fake-secret-that-is-32-characters"

// app is the profiles part of the API with its own database and file storage.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
	r2      *testr2.Fake
	notices testnotify.Fake
}

func newApp(t *testing.T) *app {
	t.Helper()
	r2, photos := testr2.New(t)
	return newAppWith(t, r2, photos)
}

func newAppWith(t *testing.T, r2 *testr2.Fake, photos storage.Bucket) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	notifier, notices := testnotify.New(t, pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/profile/history", login.ForUser(GetHistory(pool)))
	mux.HandleFunc("GET /api/v1/profile", login.ForUser(Get(pool)))
	mux.HandleFunc("PUT /api/v1/profile/basics", login.ForUser(SetBasics(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/education-and-work", login.ForUser(SetEducationAndWork(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/languages-and-height", login.ForUser(SetLanguagesAndHeight(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/texts", login.ForUser(SetTexts(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/religion", login.ForUser(SetReligion(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/marital-status-and-children", login.ForUser(SetMaritalStatusAndChildren(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/family-and-relocation", login.ForUser(SetFamilyAndRelocation(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/career-and-lifestyle", login.ForUser(SetCareerAndLifestyle(notifier)))
	mux.HandleFunc("GET /api/v1/profile/preferences", login.ForUser(ListPreferences(pool)))
	mux.HandleFunc("PUT /api/v1/profile/preferences/{field}", login.ForUser(SetPreference(notifier)))
	mux.HandleFunc("DELETE /api/v1/profile/preferences/{field}", login.ForUser(DeletePreference(notifier)))
	mux.HandleFunc("GET /api/v1/profile/privacy", login.ForUser(GetPrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/invitations", login.ForUser(SetWhoCanInvite(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/photos", login.ForUser(SetPhotoPrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/fields", login.ForUser(SetFieldVisibility(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/name", login.ForUser(SetNamePrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/chat", login.ForUser(SetChatPrivacy(pool, func(context.Context, pgtype.UUID) {})))
	mux.HandleFunc("PUT /api/v1/profile/privacy/visibility", login.ForUser(SetProfileVisibility(pool)))
	mux.HandleFunc("PUT /api/v1/profile/found-match", login.ForUser(SetFoundMatch(pool)))
	mux.HandleFunc("PUT /api/v1/profile/phone", login.ForUser(SetPhone(pool)))
	mux.HandleFunc("DELETE /api/v1/profile/phone", login.ForUser(DeletePhone(pool)))
	mux.HandleFunc("GET /api/v1/profile/photos", login.ForUser(ListPhotos(pool, photos)))
	mux.HandleFunc("POST /api/v1/profile/photos", login.ForUser(AddPhoto(notifier, photos)))
	mux.HandleFunc("PUT /api/v1/profile/photos/order", login.ForUser(OrderPhotos(notifier)))
	mux.HandleFunc("DELETE /api/v1/profile/photos/{id}", login.ForUser(DeletePhoto(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/photos/{id}/visibility", login.ForUser(SetPhotoVisibility(pool)))
	return &app{handler: httpx.Wrap(mux), pool: pool, r2: r2, notices: notices}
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

// signUp creates an account in Pakistan and returns an access token for it.
func (a *app) signUp(t *testing.T, name, accountType string) string {
	t.Helper()
	id := a.query(t, "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK') RETURNING id::text",
		name+"@example.com", accountType)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   id,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// candidate signs up someone who turned 26 a month ago.
func (a *app) candidate(t *testing.T, name, gender string) string {
	t.Helper()
	token := a.signUp(t, name, "candidate")
	a.exec(t, `INSERT INTO candidates (account_id, gender, date_of_birth)
		SELECT id, $2, $3 FROM accounts WHERE email = $1`,
		name+"@example.com", gender, time.Now().UTC().AddDate(-26, -1, 0))
	return token
}

// city returns the ID of one of the starting cities in Pakistan.
func (a *app) city(t *testing.T, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM options WHERE list = 'city' AND parent_id IS NOT NULL AND name = $1", name)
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

// expectFieldError checks that one field was refused with this message.
func expectFieldError(t *testing.T, res *httptest.ResponseRecorder, field, message string) {
	t.Helper()
	expect(t, res, http.StatusBadRequest, `{"errors":[{"field":"`+field+`","message":"`+message+
		`"}],"message":"Please check the details you entered.","statusCode":400}`)
}

// expectPart reads the profile and checks one part of it, written as JSON with
// its keys in alphabetical order.
func (a *app) expectPart(t *testing.T, token, part, want string) {
	t.Helper()
	a.expectPartOf(t, "/api/v1/profile", token, part, want)
}

// expectPartOf does the same for the answer of any address.
func (a *app) expectPartOf(t *testing.T, url, token, part, want string) {
	t.Helper()
	res := a.send("GET", url, token, "")
	var answer map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &answer); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and JSON, got %d %s", res.Code, res.Body)
	}
	got, err := json.Marshal(answer[part]) // Go writes the keys of a map in alphabetical order
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("expected %s %s, got %s", part, want, got)
	}
}

const (
	basicsURL = "/api/v1/profile/basics"
	noProfile = `{"errors":[],"message":"There is no profile yet.","statusCode":409}`
)

// basics writes a request that is right, with some answers changed.
func basics(cityID string, changes map[string]any) string {
	body := map[string]any{"firstName": "Hafsa", "lastName": "Khan", "nationalities": []string{"PK", "GB"},
		"origin": "AF", "country": "PK", "cityId": cityID}
	for field, value := range changes {
		body[field] = value
	}
	text, _ := json.Marshal(body) // simple values like these always work
	return string(text)
}

func TestACandidateSavesTheirBasicsAndReadsThemBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")

	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusNoContent, "")

	// The whole object is compared, so a date of birth in it would fail the test.
	a.expectPart(t, hafsa, "basics", `{"age":26,"city":{"id":"`+lahore+`","name":"Lahore"},"country":"PK",`+
		`"firstName":"Hafsa","gender":"female","lastName":"Khan","nationalities":["PK","GB"],"origin":"AF"}`)
	a.expectPart(t, hafsa, "missing", `["maritalStatus","sect","photo"]`)
}

func TestANewProfileHasOnlyTheCountryFromSignUp(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	a.expectPart(t, hafsa, "basics", `{"age":26,"city":null,"country":"PK","firstName":null,"gender":"female",`+
		`"lastName":null,"nationalities":[],"origin":null}`)
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)

	a.expectPart(t, hafsa, "consentStatus", `"not_needed"`)

	a.exec(t, "UPDATE accounts SET country = NULL")
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","country","city","maritalStatus","sect","photo"]`)
}

func TestSurnameAndOriginCanBeLeftOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")
	lahore := a.city(t, "Lahore")
	want := `{"age":26,"city":{"id":"` + lahore + `","name":"Lahore"},"country":"PK",` +
		`"firstName":"Ali","gender":"male","lastName":null,"nationalities":["PK"],"origin":null}`

	for _, empty := range []any{nil, ""} {
		// The section is full first, so this also proves that old answers are removed.
		expect(t, a.send("PUT", basicsURL, ali, basics(lahore, nil)), http.StatusNoContent, "")
		expect(t, a.send("PUT", basicsURL, ali, basics(lahore, map[string]any{
			"firstName": " Ali ", "nationalities": []string{"PK"}, "lastName": empty, "origin": empty,
		})), http.StatusNoContent, "")
		a.expectPart(t, ali, "basics", want)
	}

	expect(t, a.send("PUT", basicsURL, ali, basics(lahore, nil)), http.StatusNoContent, "")
	expect(t, a.send("PUT", basicsURL, ali,
		`{"firstName":"Ali","nationalities":["PK"],"country":"PK","cityId":"`+lahore+`"}`), http.StatusNoContent, "")
	a.expectPart(t, ali, "basics", want)
}

func TestAgeGoesUpOnTheBirthday(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		today, dateOfBirth string
		want               int
	}{
		{"2026-05-30", "2000-05-31", 25},
		{"2026-05-31", "2000-05-31", 26},
		{"2026-06-01", "2000-05-31", 26},
		{"2027-01-01", "2000-12-31", 26},
		// Someone born on 29 February has their birthday on 1 March in other years,
		// as in the 18+ check.
		{"2026-02-28", "2008-02-29", 17},
		{"2026-03-01", "2008-02-29", 18},
	} {
		today, _ := time.Parse("2006-01-02", c.today)
		dateOfBirth, _ := time.Parse("2006-01-02", c.dateOfBirth)
		if got := AgeOn(today, dateOfBirth); got != c.want {
			t.Errorf("born %s, on %s: expected %d, got %d", c.dateOfBirth, c.today, c.want, got)
		}
	}
}

func TestANameMustLookLikeAName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")
	const message = "Please enter a name of up to 50 letters."

	expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"firstName": nil})), "firstName", message)
	for _, name := range []string{"  ", strings.Repeat("a", 51), "Hafsa1", "Hafsa٣", "hafsa@home", "a/b", "-", "Haf\nsa", "Haf\x00sa"} {
		expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"firstName": name})), "firstName", message)
		if name != "  " { // an empty surname is fine
			expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"lastName": name})), "lastName", message)
		}
	}
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`) // nothing was saved

	// The limit counts letters, not bytes: an Urdu letter is two bytes.
	for _, name := range []string{strings.Repeat("ح", 50), "حفصہ", "Zoë", "Noor-ul-Ain", "D'Souza", "D’Souza", "M. Ali"} {
		expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"firstName": name, "lastName": name})), http.StatusNoContent, "")
	}
}

func TestNationalitiesMustBeOneToFiveRealCountries(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")

	for _, codes := range [][]string{nil, {}, {"PK", "GB", "US", "CA", "AE", "SA"}, {"PK", "PK"}, {"PK", "ZZ"}, {"pk"}, {""}} {
		expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"nationalities": codes})),
			"nationalities", "Please choose 1 to 5 countries.")
	}
	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{
		"nationalities": []string{"PK", "GB", "US", "CA", "AE"}})), http.StatusNoContent, "")

	expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"origin": "ZZ"})),
		"origin", "Please choose one of the options.")
}

func TestTheCountryMustBeOpenUnlessItIsAlreadyHers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")
	const message = "Ejaab is not available in your country yet."

	for _, country := range []any{"GB", "", nil} {
		expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"country": country})), "country", message)
	}

	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusNoContent, "")
	a.exec(t, "UPDATE settings SET value = 'GB' WHERE key = 'open_markets'")
	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"lastName": "Malik"})), http.StatusNoContent, "")

	// Ali never lived in Pakistan, so for him it is closed.
	ali := a.candidate(t, "ali", "male")
	a.exec(t, "UPDATE accounts SET country = 'GB' WHERE email = 'ali@example.com'")
	expectFieldError(t, a.send("PUT", basicsURL, ali, basics(lahore, nil)), "country", message)

	// Without a country from sign-up, an empty answer is not "the same as before".
	a.exec(t, "UPDATE accounts SET country = NULL WHERE email = 'ali@example.com'")
	expectFieldError(t, a.send("PUT", basicsURL, ali, basics(lahore, map[string]any{"country": nil})), "country", message)
}

func TestTheCityMustBeInTheListOfTheCountry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore, karachi := a.city(t, "Lahore"), a.city(t, "Karachi")
	a.exec(t, "UPDATE settings SET value = 'PK,GB' WHERE key = 'open_markets'")
	london := a.query(t, `WITH country AS (INSERT INTO options (list, name) VALUES ('city', 'GB') RETURNING id)
		INSERT INTO options (list, parent_id, name) SELECT 'city', id, 'London' FROM country RETURNING id::text`)
	refused := func(cityID string, changes map[string]any) {
		t.Helper()
		expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics(cityID, changes)), "cityId", "Please choose a city from the list.")
	}

	refused(london, nil)
	refused(a.query(t, "SELECT id::text FROM options WHERE list = 'city' AND name = 'PK'"), nil) // the country itself
	refused(a.query(t, "SELECT id::text FROM options WHERE name = 'Software engineer'"), nil)
	refused("22222222-2222-4222-8222-222222222222", nil)
	refused("not an ID", nil)
	refused("", map[string]any{"cityId": nil})

	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusNoContent, "")
	a.exec(t, "UPDATE options SET hidden = true WHERE name IN ('Lahore', 'Karachi')")
	refused(karachi, nil)
	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusNoContent, "") // already hers
	refused(lahore, map[string]any{"country": "GB"})                                          // hers, but in Pakistan

	// Users don't see the cities under a hidden country either.
	a.exec(t, "UPDATE options SET hidden = (name = 'PK') WHERE list = 'city'")
	refused(karachi, nil)
	expect(t, a.send("PUT", basicsURL, hafsa, basics(london, map[string]any{"country": "GB"})), http.StatusNoContent, "")
}

func TestOnlyACandidateWithDetailsHasAProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	lahore := a.city(t, "Lahore")

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "farhan", "representative")} {
		expect(t, a.send("GET", "/api/v1/profile", token, ""), http.StatusConflict, noProfile)
		expect(t, a.send("PUT", basicsURL, token, basics(lahore, nil)), http.StatusConflict, noProfile)
	}
}

func TestALoginIsNeededAndADeletedAccountHasNone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")
	a.exec(t, "UPDATE accounts SET deleted_at = now()")

	for _, token := range []string{"", hafsa} {
		for _, res := range []*httptest.ResponseRecorder{
			a.send("GET", "/api/v1/profile", token, ""), a.send("PUT", basicsURL, token, basics(lahore, nil)),
		} {
			if res.Code != http.StatusUnauthorized {
				t.Errorf("expected 401, got %d %s", res.Code, res.Body)
			}
		}
	}
}

func TestEveryoneReadsAndChangesOnlyTheirOwnProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	lahore, karachi := a.city(t, "Lahore"), a.city(t, "Karachi")
	aliID := a.query(t, "SELECT id::text FROM candidates WHERE gender = 'male'")

	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusNoContent, "")
	a.expectPart(t, ali, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`) // Ali's is still empty
	expect(t, a.send("PUT", basicsURL, ali, basics(karachi, map[string]any{"firstName": "Ali"})), http.StatusNoContent, "")
	// An ID in the request changes nothing: Hafsa still saves her own profile.
	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, map[string]any{"id": aliID, "accountId": aliID})), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "basics", `{"age":26,"city":{"id":"`+lahore+`","name":"Lahore"},"country":"PK",`+
		`"firstName":"Hafsa","gender":"female","lastName":"Khan","nationalities":["PK","GB"],"origin":"AF"}`)
	a.expectPart(t, ali, "basics", `{"age":26,"city":{"id":"`+karachi+`","name":"Karachi"},"country":"PK",`+
		`"firstName":"Ali","gender":"male","lastName":"Khan","nationalities":["PK","GB"],"origin":"AF"}`)
}

func TestAProblemInTheDatabaseGivesAGeneralError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	lahore := a.city(t, "Lahore")
	a.pool.Close()

	const general = `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`
	expect(t, a.send("GET", "/api/v1/profile", hafsa, ""), http.StatusInternalServerError, general)
	expect(t, a.send("PUT", basicsURL, hafsa, basics(lahore, nil)), http.StatusInternalServerError, general)
}
