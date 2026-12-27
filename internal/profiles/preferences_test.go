package profiles

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	preferencesURL = "/api/v1/profile/preferences"
	noPreferences  = `{"data":[],"maxMandatory":5,"meta":{"page":1,"pageSize":0,"total":0}}`
	notFound       = `{"errors":[],"message":"Not found.","statusCode":404}`
	answerFirst    = `{"errors":[],"message":"Please answer this question about yourself first.","statusCode":409}`
)

// prefer saves one preference, which must be accepted.
func (a *app) prefer(t *testing.T, token, field, body string) {
	t.Helper()
	expect(t, a.send("PUT", preferencesURL+"/"+field, token, body), http.StatusNoContent, "")
}

// expectPreferences reads all preferences of a user and compares them. They are
// sorted by field.
func (a *app) expectPreferences(t *testing.T, token string, want ...string) {
	t.Helper()
	count := strconv.Itoa(len(want))
	expect(t, a.send("GET", preferencesURL, token, ""), http.StatusOK,
		`{"data":[`+strings.Join(want, ",")+`],"maxMandatory":5,"meta":{"page":1,"pageSize":`+count+`,"total":`+count+`}}`)
}

func TestACandidateSavesTheirPreferencesAndReadsThemBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	expect(t, a.send("GET", preferencesURL, hafsa, ""), http.StatusOK, noPreferences)

	a.prefer(t, hafsa, "smoking", `{"level":"preferred","values":["never"]}`)
	a.prefer(t, hafsa, "age", `{"level":"mandatory","min":25,"max":30}`)

	const age, smoking = `{"field":"age","level":"mandatory","max":30,"min":25}`, `{"field":"smoking","level":"preferred","values":["never"]}`
	a.expectPreferences(t, hafsa, age, smoking)
	a.expectPreferences(t, ali) // only hers changed
}

func TestANewPreferenceReplacesTheOldOneAndCanBeRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	const age = `{"field":"age","level":"preferred","max":null,"min":27}`
	a.prefer(t, hafsa, "age", `{"level":"mandatory","min":25,"max":30}`)
	a.prefer(t, hafsa, "age", `{"level":"preferred","min":27}`)
	a.prefer(t, ali, "age", `{"level":"preferred","min":27}`)
	a.expectPreferences(t, hafsa, age)

	for range 2 { // the second time there is nothing left to remove
		expect(t, a.send("DELETE", preferencesURL+"/age", hafsa, ""), http.StatusNoContent, "")
		a.expectPreferences(t, hafsa)
	}
	a.expectPreferences(t, ali, age) // his is still there
}

func TestAPreferenceForAnUnknownFieldIsNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	for _, field := range []string{"caste", "complexion", "Sect", "alcohol"} {
		expect(t, a.send("PUT", preferencesURL+"/"+field, hafsa, `{"level":"preferred","values":["x"]}`), http.StatusNotFound, notFound)
		expect(t, a.send("DELETE", preferencesURL+"/"+field, hafsa, ""), http.StatusNotFound, notFound)
	}
}

func TestOnlyALoggedInCandidateHasPreferences(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan", "representative")

	for _, c := range []struct{ method, url string }{
		{"GET", preferencesURL}, {"PUT", preferencesURL + "/age"}, {"DELETE", preferencesURL + "/age"},
	} {
		expect(t, a.send(c.method, c.url, farhan, `{"level":"preferred","min":25}`), http.StatusConflict, noProfile)
		if res := a.send(c.method, c.url, "", `{}`); res.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d %s", res.Code, res.Body)
		}
	}
}

func TestAPreferenceWithoutALevelIsPreferred(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.prefer(t, hafsa, "smoking", `{"level":"mandatory","values":["never"]}`)

	a.prefer(t, hafsa, "smoking", `{"values":["never"]}`)
	a.prefer(t, hafsa, "madhhab", `{"level":null,"values":["hanafi"]}`)

	a.expectPreferences(t, hafsa, `{"field":"madhhab","level":"preferred","values":["hanafi"]}`,
		`{"field":"smoking","level":"preferred","values":["never"]}`)
}

// someMandatory are valid Mandatory preferences. The first five fill the limit.
var someMandatory = []struct{ field, body string }{
	{"age", `{"level":"mandatory","min":25}`},
	{"country", `{"level":"mandatory","values":["PK"]}`},
	{"heightCm", `{"level":"mandatory","min":150}`},
	{"prayer", `{"level":"mandatory","values":["always"]}`},
	{"sect", `{"level":"mandatory","values":["sunni"]}`},
	{"smoking", `{"level":"mandatory","values":["never"]}`},
	{"revert", `{"level":"mandatory","values":["true"]}`},
}

// withMandatory signs up Ali and saves the first few of someMandatory.
func (a *app) withMandatory(t *testing.T, count int) (token string) {
	t.Helper()
	ali := a.candidate(t, "ali", "male")
	for _, preference := range someMandatory[:count] {
		a.prefer(t, ali, preference.field, preference.body)
	}
	return ali
}

// expectTooMany checks that another Mandatory preference was refused.
func expectTooMany(t *testing.T, res *httptest.ResponseRecorder, limit string) {
	t.Helper()
	expect(t, res, http.StatusConflict, `{"errors":[],"message":"You already have `+limit+
		` Mandatory preferences. Please change one to Preferred first.","statusCode":409}`)
}

func TestASixthMandatoryPreferenceIsRefusedAndNothingChanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.withMandatory(t, 5)
	a.prefer(t, ali, "smoking", `{"level":"preferred","values":["never"]}`)
	before := a.send("GET", preferencesURL, ali, "").Body.String()

	expectTooMany(t, a.send("PUT", preferencesURL+"/revert", ali, `{"level":"mandatory","values":["true"]}`), "5")
	expectTooMany(t, a.send("PUT", preferencesURL+"/smoking", ali, `{"level":"mandatory","values":["trying_to_quit"]}`), "5") // from Preferred
	expectFieldError(t, a.send("PUT", preferencesURL+"/city", ali, `{"level":"mandatory","values":["not an ID"]}`),
		"values", "Please choose from the options.") // a wrong value is reported before the limit

	if after := a.send("GET", preferencesURL, ali, "").Body.String(); after != before {
		t.Errorf("expected %s, got %s", before, after)
	}

	// Hafsa has her own five, and one that becomes Preferred makes room for another.
	a.prefer(t, a.candidate(t, "hafsa", "female"), "smoking", `{"level":"mandatory","values":["never"]}`)
	a.prefer(t, ali, "age", `{"level":"preferred","min":25}`)
	a.prefer(t, ali, "smoking", `{"level":"mandatory","values":["never"]}`)
}

func TestWithFiveMandatoryPreferencesOneCanStillBeEdited(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.withMandatory(t, 5)

	a.prefer(t, ali, "age", `{"level":"mandatory","min":30}`)
	a.prefer(t, ali, "smoking", `{"level":"preferred","values":["never"]}`)

	a.expectPreferences(t, ali, `{"field":"age","level":"mandatory","max":null,"min":30}`,
		`{"field":"country","level":"mandatory","values":["PK"]}`,
		`{"field":"heightCm","level":"mandatory","max":null,"min":150}`,
		`{"field":"prayer","level":"mandatory","values":["always"]}`,
		`{"field":"sect","level":"mandatory","values":["sunni"]}`,
		`{"field":"smoking","level":"preferred","values":["never"]}`)
}

// setLimit changes the limit in the database. Changing it as an admin is tested
// in internal/admin.
func (a *app) setLimit(t *testing.T, limit string) {
	t.Helper()
	a.exec(t, "UPDATE settings SET value = $1 WHERE key = 'max_mandatory_preferences'", limit)
}

func TestAHigherLimitWorksAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.withMandatory(t, 5)

	a.setLimit(t, "7")

	a.prefer(t, ali, "smoking", `{"level":"mandatory","values":["never"]}`)
	if got := a.send("GET", preferencesURL, ali, "").Body.String(); !strings.Contains(got, `"maxMandatory":7`) {
		t.Errorf("expected a limit of 7, got %s", got)
	}
	a.prefer(t, ali, "revert", `{"level":"mandatory","values":["true"]}`)
	expectTooMany(t, a.send("PUT", preferencesURL+"/hijab", ali, `{"level":"mandatory","values":["hijab"]}`), "7")
}

func TestALowerLimitKeepsWhatIsThereButAllowsNoMore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.withMandatory(t, 5)
	addSmoking := func() *httptest.ResponseRecorder {
		return a.send("PUT", preferencesURL+"/smoking", ali, `{"level":"mandatory","values":["never"]}`)
	}

	a.setLimit(t, "3")

	if got := a.query(t, "SELECT count(*)::text FROM preferences WHERE level = 'mandatory'"); got != "5" {
		t.Errorf("expected 5 Mandatory preferences, got %s", got)
	}
	a.prefer(t, ali, "age", `{"level":"mandatory","min":30}`)      // one of his five
	for _, field := range []string{"age", "country", "heightCm"} { // he has 5, then 4, then 3
		expectTooMany(t, addSmoking(), "3")
		expect(t, a.send("DELETE", preferencesURL+"/"+field, ali, ""), http.StatusNoContent, "")
	}
	expect(t, addSmoking(), http.StatusNoContent, "")
}

func TestOfTwoNewMandatoryPreferencesAtTheSameMomentOnlyOneIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.withMandatory(t, 4)

	for range 30 { // the requests must overlap, so one try could miss a mistake
		a.exec(t, "DELETE FROM preferences WHERE field IN ('smoking', 'revert')")

		var group sync.WaitGroup
		codes := make([]int, 2)
		for i, preference := range someMandatory[5:7] {
			group.Go(func() {
				codes[i] = a.send("PUT", preferencesURL+"/"+preference.field, ali, preference.body).Code
			})
		}
		group.Wait()

		slices.Sort(codes)
		if want := []int{http.StatusNoContent, http.StatusConflict}; !slices.Equal(codes, want) {
			t.Fatalf("expected %v, got %v", want, codes)
		}
		if got := a.query(t, "SELECT count(*)::text FROM preferences WHERE level = 'mandatory'"); got != "5" {
			t.Fatalf("expected 5 Mandatory preferences, got %s", got)
		}
	}
}

func TestWhatAPreferenceMayHold(t *testing.T) {
	t.Parallel()
	const (
		onlyPreferred = "level: This can only be Preferred."
		wrongLevel    = "level: Please choose one of the options."
		wrongValues   = "values: Please choose from the options."
		wrongRange    = "min: Please enter a valid range."
	)
	number := func(n float64) *float64 { return &n }
	many := strings.Split(strings.Repeat("PK ", 51), " ")[:51]
	values := func(level string, values ...string) preferenceInput {
		return preferenceInput{Level: level, Values: values}
	}
	for _, c := range []struct {
		field, gender string
		input         preferenceInput
		want          string // empty when it is accepted
	}{
		{"sect", "female", values("mandatory", "sunni", "just_muslim"), ""},
		{"maritalStatus", "female", values("mandatory", "never_married", "divorced", "widowed", "annulled", "divorce_in_progress"), ""},
		{"movement", "female", values("preferred", "deobandi", "twelver", "other"), ""},
		{"madhhab", "female", values("preferred", "hanafi", "jafari"), ""},
		{"practice", "female", values("mandatory", "very_practising", "not_practising"), ""},
		{"prayer", "female", values("mandatory", "always", "rarely"), ""},
		{"halalDiet", "female", values("mandatory", "strictly_halal"), ""},
		{"revert", "female", values("mandatory", "true", "false"), ""},
		{"smoking", "female", values("mandatory", "never", "trying_to_quit"), ""},
		{"nationality", "female", values("mandatory", "PK", "GB"), ""},
		{"country", "female", values("mandatory", "AE"), ""},

		// Some fields can only be Preferred.
		{"marriageTimeline", "female", values("mandatory"), onlyPreferred},
		{"familyRole", "female", values("mandatory"), onlyPreferred},
		{"movement", "female", values("mandatory", "deobandi"), onlyPreferred},
		{"madhhab", "female", values("mandatory", "hanafi"), onlyPreferred},
		{"marriageTimeline", "female", values("preferred"), ""},
		{"familyRole", "female", values("preferred"), ""},
		{"livingArrangement", "female", values("mandatory"), ""},
		{"sect", "female", values("Mandatory", "sunni"), wrongLevel},
		{"sect", "female", values("no_preference", "sunni"), wrongLevel},

		{"sect", "female", values("mandatory", "prefer_not_to_say"), wrongValues},
		{"practice", "female", values("preferred", "practising", "prefer_not_to_say"), wrongValues},
		{"prayer", "female", values("preferred", "prefer_not_to_say"), wrongValues},
		{"sect", "female", values("preferred"), wrongValues},
		{"sect", "female", values("preferred", "sunni", "Shia"), wrongValues},
		{"sect", "female", values("preferred", ""), wrongValues},
		{"revert", "female", values("preferred", "yes"), wrongValues},
		{"country", "female", values("preferred", "PK", "ZZ"), wrongValues},
		{"nationality", "female", values("preferred", "pk"), wrongValues},
		{"country", "female", values("preferred"), wrongValues},
		{"country", "female", values("preferred", many...), wrongValues},
		{"city", "female", values("preferred"), wrongValues},

		{"hijab", "male", values("mandatory", "hijab", "niqab", "neither"), ""},
		{"beard", "male", values("preferred", "true"), wrongValues},
		{"beard", "female", values("mandatory", "true", "false"), ""},
		{"hijab", "female", values("preferred", "hijab"), wrongValues},

		{"age", "male", preferenceInput{Level: "mandatory", Min: number(18), Max: number(100)}, ""},
		{"age", "male", preferenceInput{Level: "mandatory", Min: number(25), Max: number(25)}, ""},
		{"age", "male", preferenceInput{Level: "preferred", Max: number(30)}, ""},
		{"age", "male", preferenceInput{Level: "preferred", Min: number(17), Max: number(30)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred", Max: number(17)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred", Min: number(25), Max: number(101)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred", Min: number(31), Max: number(30)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred", Min: number(25.5)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred", Min: number(1e300)}, wrongRange},
		{"age", "male", preferenceInput{Level: "preferred"}, wrongRange},
		{"heightCm", "male", preferenceInput{Level: "mandatory", Min: number(120), Max: number(230)}, ""},
		{"heightCm", "male", preferenceInput{Level: "preferred", Min: number(119)}, wrongRange},
		{"heightCm", "male", preferenceInput{Level: "preferred", Max: number(231)}, wrongRange},
	} {
		got := ""
		var wrong wrongAnswer
		if err := checkPreference(c.field, c.gender, c.input); errors.As(err, &wrong) {
			got = wrong.field + ": " + wrong.message
		} else if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s of a %s candidate, %+v: expected %q, got %q", c.field, c.gender, c.input, c.want, got)
		}
	}
}

func TestAWrongPreferenceIsRefusedAndTheOldOneStays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")
	a.prefer(t, ali, "sect", `{"level":"mandatory","values":["sunni","just_muslim"]}`)

	expectFieldError(t, a.send("PUT", preferencesURL+"/sect", ali, `{"level":"mandatory","values":["prefer_not_to_say"]}`),
		"values", "Please choose from the options.")
	expectFieldError(t, a.send("PUT", preferencesURL+"/beard", ali, `{"level":"preferred","values":["true"]}`),
		"values", "Please choose from the options.")

	a.expectPreferences(t, ali, `{"field":"sect","level":"mandatory","values":["sunni","just_muslim"]}`)
}

func TestAPreferenceKeepsOnlyWhatItsFieldNeeds(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")

	a.prefer(t, ali, "age", `{"level":"preferred","min":25,"values":["PK"]}`)
	a.prefer(t, ali, "country", `{"level":"preferred","min":500,"max":2,"values":["PK","GB","PK"]}`)

	a.expectPreferences(t, ali, `{"field":"age","level":"preferred","max":null,"min":25}`,
		`{"field":"country","level":"preferred","values":["PK","GB"]}`)
}

func TestPreferredOptionsMustBeInTheirList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	engineer, it := a.option(t, "profession", "Software engineer"), a.option(t, "profession", "IT")
	english, urdu := a.option(t, "language", "English"), a.option(t, "language", "Urdu")
	refused := func(field string, ids ...string) {
		t.Helper()
		expectFieldError(t, a.send("PUT", preferencesURL+"/"+field, hafsa,
			`{"level":"preferred","values":["`+strings.Join(ids, `","`)+`"]}`), "values", "Please choose from the options.")
	}

	for field, id := range map[string]string{
		"profession": it, "language": english, "city": a.city(t, "Lahore"),
		"educationLevel": a.option(t, "education_level", "Diploma"), "fieldOfStudy": a.option(t, "field_of_study", "Dentistry"),
	} {
		a.prefer(t, hafsa, field, `{"level":"mandatory","values":["`+id+`"]}`)
		refused(field, id, "22222222-2222-4222-8222-222222222222")
		refused(field, "not an ID")
		expect(t, a.send("DELETE", preferencesURL+"/"+field, hafsa, ""), http.StatusNoContent, "")
	}
	refused("language", engineer) // from another list

	// A first-level option and one under it. The same ID in capitals is saved once.
	a.prefer(t, hafsa, "profession", `{"level":"preferred","values":["`+it+`","`+engineer+`","`+strings.ToUpper(it)+`"]}`)
	a.expectPreferences(t, hafsa, `{"field":"profession","level":"preferred","values":["`+it+`","`+engineer+`"]}`)

	// An option that she already has stays allowed after it is hidden, but not a new one.
	a.prefer(t, hafsa, "language", `{"level":"preferred","values":["`+urdu+`"]}`)
	a.exec(t, "UPDATE options SET hidden = true WHERE list = 'language'")
	refused("language", urdu, english)
	a.prefer(t, hafsa, "language", `{"level":"mandatory","values":["`+urdu+`"]}`)
}

func TestAPreferenceThatComparesAnswersNeedsHerOwnAnswer(t *testing.T) {
	t.Parallel()
	const maritalURL, careerURL = "/api/v1/profile/marital-status-and-children", "/api/v1/profile/career-and-lifestyle"
	for _, c := range []struct{ field, url, answer string }{
		{"livingArrangement", familyURL, `{"livingArrangement":"separate_home"}`},
		{"relocation", familyURL, `{"relocation":"willing"}`},
		{"familyRole", familyURL, `{"familyRole":"joint_decision"}`},
		{"futureChildren", maritalURL, `{"futureChildren":"want"}`},
		{"existingChildren", maritalURL, `{"acceptPartnerWithChildren":"open"}`},
		{"partnerCareer", careerURL, `{"partnerCareer":"flexible"}`},
		{"marriageTimeline", careerURL, `{"marriageTimeline":"not_sure"}`},
	} {
		t.Run(c.field, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
			const preferred = `{"level":"preferred"}`
			saved := `{"field":"` + c.field + `","level":"preferred"}`
			const revert = `{"field":"revert","level":"preferred","values":["true"]}`

			expect(t, a.send("PUT", preferencesURL+"/"+c.field, hafsa, preferred), http.StatusConflict, answerFirst)
			a.expectPreferences(t, hafsa)

			expect(t, a.send("PUT", c.url, ali, c.answer), http.StatusNoContent, "")
			expect(t, a.send("PUT", preferencesURL+"/"+c.field, hafsa, preferred), http.StatusConflict, answerFirst) // only Ali answered
			expect(t, a.send("PUT", c.url, hafsa, c.answer), http.StatusNoContent, "")
			for _, token := range []string{hafsa, ali} {
				a.prefer(t, token, c.field, preferred)
				a.prefer(t, token, "revert", `{"level":"preferred","values":["true"]}`)
			}

			// Saving the section with the same answer keeps the preference.
			expect(t, a.send("PUT", c.url, hafsa, c.answer), http.StatusNoContent, "")
			a.expectPreferences(t, hafsa, sorted(saved, revert)...)

			// Emptying her answer removes only this preference, and only hers.
			expect(t, a.send("PUT", c.url, hafsa, `{}`), http.StatusNoContent, "")
			a.expectPreferences(t, hafsa, revert)
			a.expectPreferences(t, ali, sorted(saved, revert)...)
		})
	}
}

// sorted puts preferences in the order of their fields, which come first in the text.
func sorted(preferences ...string) []string {
	slices.Sort(preferences)
	return preferences
}

func TestAMissingMandatoryLimitIsAServerError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.exec(t, "DELETE FROM settings WHERE key = 'max_mandatory_preferences'")

	expect(t, a.send("PUT", "/api/v1/profile/preferences/age", hafsa, `{"level":"mandatory","min":25,"max":30}`),
		http.StatusInternalServerError, `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`)
}
