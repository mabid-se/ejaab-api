package matching

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	preferencesURL = "/api/v1/profile/preferences"
	neverSmoking   = `{"values":["never"]}`
)

// women adds this many discoverable women with the same answers, written as SQL.
func (a *app) women(t *testing.T, count int, columns string) {
	t.Helper()
	a.exec(t, `WITH added AS (
			INSERT INTO accounts (email) SELECT gen_random_uuid() || '@example.com' FROM generate_series(1, $1::int) RETURNING id)
		INSERT INTO candidates (account_id, first_name, gender, date_of_birth, country, verification_status, approval_status)
		SELECT id, 'New', 'female', '2000-01-01', 'PK', 'verified', 'approved' FROM added`, count)
	a.exec(t, "UPDATE candidates SET first_name = 'Woman', "+columns+" WHERE first_name = 'New'")
}

// prefer saves a preference with accepted values. Without values, own answers are compared.
func (a *app) prefer(t *testing.T, name, field, level string, values ...string) {
	t.Helper()
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, $2, $3, $4 FROM candidates WHERE first_name = $1`, name, field, level, values)
}

// expectEffect checks the whole answer, so nothing else can be in it.
func (a *app) expectEffect(t *testing.T, token, field, body, effect string, suggestPreferred bool) {
	t.Helper()
	expect(t, a.send("POST", preferencesURL+"/"+field+"/effect", token, body), http.StatusOK,
		fmt.Sprintf(`{"effect":%q,"suggestPreferred":%t}`, effect, suggestPreferred))
}

func TestTheEffectOfAMandatoryPreferenceIsInWords(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 40, "smoking = 'never'")

	for _, test := range []struct {
		smokers int // of the 40 women
		effect  string
		suggest bool
	}{
		{0, "few", false}, {9, "few", false},
		{10, "some", false}, {20, "some", false}, // exactly a quarter, and exactly a half
		{21, "most", false}, {30, "most", false}, // 10 remain
		{31, "most", true}, {40, "most", true},
	} {
		t.Log(test.smokers, "smokers") // shown only when the test fails
		a.exec(t, `UPDATE candidates SET smoking = CASE WHEN id IN (
				SELECT id FROM candidates WHERE gender = 'female' ORDER BY id LIMIT $1) THEN 'regularly' ELSE 'never' END
			WHERE gender = 'female'`, test.smokers)
		a.expectEffect(t, ali, "smoking", neverSmoking, test.effect, test.suggest)
	}
}

func TestWithFewerThan20PeopleTheEffectIsUnknown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.expectEffect(t, ali, "smoking", neverSmoking, "unknown", false)
	a.women(t, 19, "smoking = 'regularly'")
	// Whoever he can't find doesn't count.
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Waiting", "female")
	a.change(t, "Waiting", "approval_status = 'pending'")
	a.candidate(t, "Hafsa", "female")
	a.event(t, "Hafsa", "blocked", "Ali")
	a.expectEffect(t, ali, "smoking", neverSmoking, "unknown", false)

	a.undo(t, "Hafsa", "blocked", "Ali")
	a.expectEffect(t, ali, "smoking", neverSmoking, "most", true)
}

func TestOnlyThePeopleWhomHisOtherMandatoryPreferencesLeaveCount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 20, "sect = 'sunni', smoking = 'never'")
	a.women(t, 20, "sect = 'shia', smoking = 'regularly'")
	a.expectEffect(t, ali, "smoking", neverSmoking, "some", false)

	a.prefer(t, "Ali", "sect", "preferred", "sunni") // hides nobody
	a.expectEffect(t, ali, "smoking", neverSmoking, "some", false)
	a.exec(t, "UPDATE preferences SET level = 'mandatory'")
	a.expectEffect(t, ali, "smoking", neverSmoking, "few", false)
	a.prefer(t, "Ali", "country", "mandatory", "GB")
	a.expectEffect(t, ali, "smoking", neverSmoking, "unknown", false)
}

func TestThePreferenceThatHeAlreadyHasIsReplacedAndNothingIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 20, "smoking = 'never'")
	a.women(t, 10, "smoking = 'regularly'")
	a.prefer(t, "Ali", "smoking", "mandatory", "regularly")

	for range 2 { // the same the second time, so asking changed nothing
		a.expectEffect(t, ali, "smoking", neverSmoking, "some", false)
	}
	saved := a.query(t, "SELECT string_agg(field || ' ' || level || ' ' || accepted_values::text, ',') FROM preferences")
	if saved != "smoking mandatory {regularly}" {
		t.Errorf("the saved preferences changed: %s", saved)
	}
}

func TestTheEffectComparesOptionsRangesAndOwnAnswers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.change(t, "Ali", "living_arrangement = 'separate_home'")
	// 15 women have every answer that he looks for, and 15 have another one.
	columns := func(city, education, study, profession string) string {
		return fmt.Sprintf("city_id = '%s', education_level_id = '%s', field_of_study_id = '%s', profession_id = '%s'",
			a.option(t, "city", city), a.option(t, "education_level", education),
			a.option(t, "field_of_study", study), a.option(t, "profession", profession))
	}
	a.women(t, 15, "height_cm = 165, living_arrangement = 'flexible', "+columns("Karachi", "MPhil", "Mechanical", "Doctor"))
	a.women(t, 15, "height_cm = 150, living_arrangement = 'with_my_family', "+columns("Quetta", "Diploma", "Dentistry", "Pilot"))
	for height, language := range map[int]string{165: "Urdu", 150: "Dutch"} {
		a.exec(t, `INSERT INTO candidate_languages (candidate_id, option_id, level)
			SELECT id, $1::uuid, 'fluent' FROM candidates WHERE height_cm = $2`, a.option(t, "language", language), height)
	}

	for _, test := range []struct{ field, list, option string }{
		{"city", "city", "Karachi"}, {"educationLevel", "education_level", "MPhil"}, {"language", "language", "Urdu"},
		{"fieldOfStudy", "field_of_study", "Mechanical"}, {"profession", "profession", "Doctor"},
		// the first level includes everything under it
		{"fieldOfStudy", "field_of_study", "Engineering"}, {"profession", "profession", "Healthcare"},
	} {
		t.Log(test.field, test.option)
		a.expectEffect(t, ali, test.field, `{"values":["`+a.option(t, test.list, test.option)+`"]}`, "some", false)
	}
	a.expectEffect(t, ali, "city", `{"values":["`+a.option(t, "city", "PK")+`"]}`, "few", false)
	a.expectEffect(t, ali, "heightCm", `{"min":160,"max":null}`, "some", false)
	a.expectEffect(t, ali, "livingArrangement", `{}`, "some", false)
}

func TestAWrongMandatoryPreferenceHasNoEffect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	ask := func(field, body string) *httptest.ResponseRecorder {
		return a.send("POST", preferencesURL+"/"+field+"/effect", ali, body)
	}
	expect(t, ask("caste", neverSmoking), http.StatusNotFound, `{"errors":[],"message":"Not found.","statusCode":404}`)
	expect(t, ask("smoking", `[`), http.StatusBadRequest, `{"errors":[],"message":"The request could not be read.","statusCode":400}`)
	expectFieldError(t, ask("smoking", `{}`), "values", chooseOptions)
	expectFieldError(t, ask("smoking", `{"values":["prefer_not_to_say"]}`), "values", chooseOptions)
	expectFieldError(t, ask("beard", `{"values":["true"]}`), "values", chooseOptions) // only for a woman
	expectFieldError(t, ask("city", `{"values":["`+a.option(t, "language", "Urdu")+`"]}`), "values", chooseOptions)
	expectFieldError(t, ask("age", `{"min":30,"max":25}`), "min", wrongRange)
	expectFieldError(t, ask("movement", `{"level":"preferred","values":["deobandi"]}`), "level", "This can only be Preferred.")
	expect(t, ask("relocation", `{}`), http.StatusConflict,
		`{"errors":[],"message":"Please answer this question about yourself first.","statusCode":409}`)
}

func TestWhoMayEditThePreferencesMayAskForTheEffect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 20, "smoking = 'never'")
	a.change(t, "Ali", "verification_status = 'not_submitted', approval_status = 'draft'") // he may not be verified yet
	a.expectEffect(t, ali, "smoking", neverSmoking, "few", false)

	const url = preferencesURL + "/smoking/effect"
	a.expectEffect(t, a.represent(t, "Farhan", "Ali", "assistant", "edit_profile"), "smoking", neverSmoking, "few", false)
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expect(t, a.send("POST", url, wali, neverSmoking), http.StatusForbidden, noPermission)
	expect(t, a.send("POST", url, a.signUp(t, "New", "candidate"), neverSmoking), http.StatusConflict,
		`{"errors":[],"message":"There is no profile yet.","statusCode":409}`)
	expect(t, a.send("POST", url, "", neverSmoking), http.StatusUnauthorized,
		`{"errors":[],"message":"Please log in again.","statusCode":401}`)
}

func TestUntilTheBasicsAreSavedHisCountryIsTheOneFromSignUp(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 20, "relocation = 'willing', relocation_countries = '{PK}'")
	a.change(t, "Ali", "first_name = NULL, country = NULL, city_id = NULL, relocation = 'either'")
	a.expectEffect(t, ali, "relocation", `{}`, "few", false)
}
