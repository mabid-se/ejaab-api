package matching

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// filters writes a search with these filters.
func filters(list ...string) string { return `{"filters":[` + strings.Join(list, ",") + `]}` }

func TestEveryFilterFieldFindsAMatchAndLeavesOutAMiss(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Sara", "female")
	quoted := func(list, name string) string { return "'" + a.option(t, list, name) + "'" }
	id := func(list, name string) string { return `"` + a.option(t, list, name) + `"` }

	// Hafsa has the answer that matches and Sara has another one. For the beard it is Ali
	// and Bilal.
	for _, test := range []struct{ field, match, miss, filter string }{
		{"heightCm", "height_cm = 165", "height_cm = 164", `"min":165,"max":165`},
		{"maritalStatus", "marital_status = 'widowed'", "marital_status = 'divorced'", `"values":["widowed","annulled"]`},
		{"sect", "sect = 'sunni'", "sect = 'shia'", `"values":["sunni"]`},
		{"practice", "practice = 'practising'", "practice = 'prefer_not_to_say'", `"values":["practising"]`},
		{"prayer", "prayer = 'always'", "prayer = 'rarely'", `"values":["always"]`},
		{"hijab", "hijab = 'niqab'", "hijab = 'neither'", `"values":["hijab","niqab"]`},
		{"beard", "beard = true", "beard = false", `"values":["true"]`},
		{"halalDiet", "halal_diet = 'mostly'", "halal_diet = 'not_particular'", `"values":["mostly"]`},
		{"revert", "revert = false", "revert = true", `"values":["false"]`},
		{"smoking", "smoking = 'never'", "smoking = 'regularly'", `"values":["never"]`},
		{"nationality", "nationalities = '{PK,GB}'", "nationalities = '{PK,AE}'", `"values":["GB","US"]`},
		{"country", "country = 'GB'", "country = 'PK'", `"values":["GB"]`},
		{"city", "city_id = " + quoted("city", "Karachi"), "city_id = " + quoted("city", "Lahore"),
			`"values":[` + id("city", "Karachi") + `]`},
		{"educationLevel", "education_level_id = " + quoted("education_level", "MPhil"),
			"education_level_id = " + quoted("education_level", "Diploma"), `"values":[` + id("education_level", "MPhil") + `]`},
		{"fieldOfStudy", "field_of_study_id = " + quoted("field_of_study", "Civil"),
			"field_of_study_id = " + quoted("field_of_study", "Chemical"), `"values":[` + id("field_of_study", "Civil") + `]`},
		{"profession", "profession_id = " + quoted("profession", "Doctor"),
			"profession_id = " + quoted("profession", "Nurse"), `"values":[` + id("profession", "Doctor") + `]`},
	} {
		token, match, miss := ali, "Hafsa", "Sara"
		if test.field == "beard" {
			token, match, miss = hafsa, "Ali", "Bilal"
		}
		a.change(t, match, test.match)
		a.change(t, miss, test.miss)
		a.expectFound(t, token, filters(`{"field":"`+test.field+`",`+test.filter+`}`), match)
	}

	a.exec(t, `INSERT INTO candidate_languages (candidate_id, option_id, level) SELECT candidates.id, options.id, 'basic'
		FROM candidates JOIN options ON list = 'language'
			AND (first_name = 'Hafsa' AND name IN ('Urdu', 'Pashto') OR first_name = 'Sara' AND name = 'Urdu')`)
	a.expectFound(t, ali, filters(`{"field":"language","values":[`+id("language", "Pashto")+`]}`), "Hafsa")
}

func TestAnAgeFilterCountsFromTheBirthday(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	today := time.Now().UTC()
	for name, born := range map[string]time.Time{
		"Almost25": today.AddDate(-25, 0, 1), "Is25": today.AddDate(-25, 0, 0), // 25 today
		"Is30": today.AddDate(-31, 0, 1), "Is31": today.AddDate(-31, 0, 0),
	} {
		a.candidate(t, name, "female")
		a.change(t, name, "date_of_birth = $1", born)
	}
	a.exec(t, "UPDATE candidates SET created_at = date_of_birth") // so the youngest is first

	a.expectFound(t, ali, filters(`{"field":"age","min":25,"max":30}`), "Is25", "Is30")
	a.expectFound(t, ali, filters(`{"field":"age","max":25}`), "Almost25", "Is25")
	a.expectFound(t, ali, filters(`{"field":"age","min":31,"max":null}`), "Is31")
}

func TestAllFiltersMustMatchButOneValueIsEnough(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	lahore, karachi := a.option(t, "city", "Lahore"), a.option(t, "city", "Karachi")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.change(t, "Sara", "city_id = $1", karachi)
	a.candidate(t, "Quetta", "female")
	a.change(t, "Quetta", "city_id = $1", a.option(t, "city", "Quetta"))
	a.candidate(t, "Older", "female")
	a.change(t, "Older", "date_of_birth = '1980-01-01'")

	// An ID in capitals is the same ID.
	cities := fmt.Sprintf(`{"field":"city","values":[%q,%q]}`, lahore, strings.ToUpper(karachi))
	a.expectFound(t, ali, filters(`{"field":"age","min":25,"max":30}`, cities), "Sara", "Hafsa")
}

func TestAFirstLevelOptionIncludesEverythingUnderIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	engineering := a.option(t, "field_of_study", "Engineering")
	for name, study := range map[string]string{"Hafsa": "Engineering", "Sara": "Mechanical", "Law": "Law"} {
		a.candidate(t, name, "female")
		a.change(t, name, "field_of_study_id = $1", a.option(t, "field_of_study", study))
	}
	a.exec(t, "UPDATE candidates SET created_at = '2026-01-01' WHERE first_name = 'Hafsa'")

	a.expectFound(t, ali, filters(`{"field":"fieldOfStudy","values":["`+engineering+`"]}`), "Sara", "Hafsa")
}

func TestMandatoryPreferencesOfOthersDoNotHideThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.change(t, "Ali", "country = 'GB'")
	a.candidate(t, "Hafsa", "female")
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, 'country', 'mandatory', '{PK}' FROM candidates WHERE first_name = 'Hafsa'`)

	a.expectFound(t, ali, `{}`, "Hafsa")
}

// Every filter except age, which can't be hidden, with the field that hides its answer.
func TestAHiddenOrEmptyAnswerIsNotFoundByItsFilter(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := func(list, name string) string { return a.option(t, list, name) }
	study, work, level := id("field_of_study", "Law"), id("profession", "Doctor"), id("education_level", "MPhil")
	a.exec(t, `UPDATE candidates SET height_cm = 165, marital_status = 'widowed', sect = 'sunni', practice = 'practising',
		prayer = 'always', halal_diet = 'mostly', revert = false, smoking = 'never',
		education_level_id = $1, field_of_study_id = $2, profession_id = $3`, level, study, work)
	a.change(t, "Hafsa", "hijab = 'hijab'")
	a.change(t, "Ali", "beard = true")
	a.exec(t, `INSERT INTO candidate_languages SELECT id, $1, 'fluent' FROM candidates`, id("language", "Urdu"))

	tests := []struct{ field, hiddenBy, filter string }{
		{"heightCm", "height", `"min":160`},
		{"maritalStatus", "maritalStatus", `"values":["widowed"]`},
		{"sect", "sect", `"values":["sunni"]`},
		{"practice", "practice", `"values":["practising"]`},
		{"prayer", "prayer", `"values":["always"]`},
		{"hijab", "hijab", `"values":["hijab"]`},
		{"beard", "beard", `"values":["true"]`},
		{"halalDiet", "halalDiet", `"values":["mostly"]`},
		{"revert", "revert", `"values":["false"]`},
		{"smoking", "smoking", `"values":["never"]`},
		{"nationality", "nationalities", `"values":["PK"]`},
		{"country", "residence", `"values":["PK"]`},
		{"city", "residence", `"values":["` + id("city", "Lahore") + `"]`},
		{"educationLevel", "education", `"values":["` + level + `"]`},
		{"fieldOfStudy", "education", `"values":["` + study + `"]`},
		{"profession", "profession", `"values":["` + work + `"]`},
		{"language", "languages", `"values":["` + id("language", "Urdu") + `"]`},
	}
	who := func(field string) (token, found string) {
		if field == "beard" {
			return hafsa, "Ali"
		}
		return ali, "Hafsa"
	}
	for _, test := range tests {
		token, found := who(test.field)
		filter := filters(`{"field":"` + test.field + `",` + test.filter + `}`)
		// A choice about another field changes nothing.
		a.exec(t, "INSERT INTO field_visibility SELECT id, 'aboutMe', 'only_me' FROM candidates")
		a.expectFound(t, token, filter, found)
		for _, hidden := range []string{"only_me", "accepted_connections"} {
			a.exec(t, "INSERT INTO field_visibility SELECT id, $1, $2 FROM candidates", test.hiddenBy, hidden)
			a.expectFound(t, token, filter)
			a.expectFound(t, token, `{}`, found)
			a.exec(t, "DELETE FROM field_visibility WHERE field = $1", test.hiddenBy)
		}
		a.exec(t, "INSERT INTO field_visibility SELECT id, $1, 'verified_users' FROM candidates", test.hiddenBy)
		a.expectFound(t, token, filter, found)
		a.exec(t, "DELETE FROM field_visibility")
	}

	a.exec(t, "DELETE FROM candidate_languages")
	a.exec(t, `UPDATE candidates SET height_cm = NULL, marital_status = NULL, sect = NULL, practice = NULL, prayer = NULL,
		hijab = NULL, beard = NULL, halal_diet = NULL, revert = NULL, smoking = NULL, nationalities = '{}', country = NULL,
		city_id = NULL, education_level_id = NULL, field_of_study_id = NULL, profession_id = NULL`)
	for _, test := range tests {
		token, found := who(test.field)
		a.expectFound(t, token, filters(`{"field":"`+test.field+`",`+test.filter+`}`))
		a.expectFound(t, token, `{}`, found)
	}
}

func TestWrongFiltersAreRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	lahore, urdu := a.option(t, "city", "Lahore"), a.option(t, "language", "Urdu")
	hidden := a.option(t, "city", "Quetta")
	a.exec(t, "UPDATE options SET hidden = true WHERE id = $1", hidden)

	// Fields that don't exist, or that search doesn't offer.
	for _, field := range []string{"caste", "", "Age", "movement", "madhhab", "relocation", "gender"} {
		expectFieldError(t, a.search(ali, filters(`{"field":"`+field+`","values":["other"]}`)), "filters[0].field", chooseOptions)
	}
	never := `{"field":"smoking","values":["never"]}`
	expectFieldError(t, a.search(ali, filters(never, never)), "filters[1].field", chooseOptions)

	for _, wrong := range []string{
		`"smoking"`, `"smoking","values":[]`, `"smoking","values":["often"]`, `"smoking","values":["never","often"]`,
		`"practice","values":["prefer_not_to_say"]`, `"country","values":["XX"]`, `"beard","values":["true"]`,
		`"city","values":["Lahore"]`, `"city","values":["` + urdu + `"]`, `"city","values":["` + hidden + `"]`,
		`"smoking","values":["never"` + strings.Repeat(`,"never"`, 50) + `]`,
	} {
		expectFieldError(t, a.search(ali, filters(`{"field":`+wrong+`}`)), "filters[0].values", chooseOptions)
	}
	expectFieldError(t, a.search(hafsa, filters(`{"field":"hijab","values":["hijab"]}`)), "filters[0].values", chooseOptions)

	for _, wrong := range []string{
		`"age"`, `"age","min":17`, `"age","max":101`, `"age","min":30,"max":25`, `"age","min":25.5`, `"heightCm","min":100`,
	} {
		expectFieldError(t, a.search(ali, filters(never, `{"field":`+wrong+`}`)), "filters[1].min", wrongRange)
	}

	expect(t, a.search(ali, `{"filters":"age"}`), http.StatusBadRequest,
		`{"errors":[],"message":"The request could not be read.","statusCode":400}`)
	a.expectFound(t, ali, filters(`{"field":"city","values":["`+lahore+`","`+lahore+`"]}`), "Hafsa")
}
