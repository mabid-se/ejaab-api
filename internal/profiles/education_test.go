package profiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	workURL   = "/api/v1/profile/education-and-work"
	emptyWork = `{"educationLevel":null,"fieldOfStudy":null,"jobTitle":null,"profession":null}`
)

// option returns the ID of one of the starting options.
func (a *app) option(t *testing.T, list, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM options WHERE list = $1 AND name = $2", list, name)
}

// work writes a request with these answers. An answer can also be nil.
func work(level, field, profession, jobTitle any) string {
	text, _ := json.Marshal(map[string]any{"educationLevelId": level, "fieldOfStudyId": field,
		"professionId": profession, "jobTitle": jobTitle}) // simple values like these always work
	return string(text)
}

func TestACandidateSavesTheirEducationAndWork(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	level := a.option(t, "education_level", "Master's")
	field := a.option(t, "field_of_study", "Software engineering")
	profession := a.option(t, "profession", "Software engineer")
	a.expectPart(t, hafsa, "educationAndWork", emptyWork)

	expect(t, a.send("PUT", workURL, hafsa, work(level, field, profession, " Senior engineer ")), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "educationAndWork", `{"educationLevel":{"id":"`+level+`","name":"Master's","parentName":null},`+
		`"fieldOfStudy":{"id":"`+field+`","name":"Software engineering","parentName":"Computer science and IT"},`+
		`"jobTitle":"Senior engineer",`+
		`"profession":{"id":"`+profession+`","name":"Software engineer","parentName":"IT"}}`)
	a.expectPart(t, ali, "educationAndWork", emptyWork) // only her own profile changed

	// None of these answers is needed to go live.
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)
}

func TestAFirstLevelOptionIsEnough(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")
	field, profession := a.option(t, "field_of_study", "Engineering"), a.option(t, "profession", "IT")

	expect(t, a.send("PUT", workURL, ali, work(nil, field, profession, nil)), http.StatusNoContent, "")

	a.expectPart(t, ali, "educationAndWork", `{"educationLevel":null,`+
		`"fieldOfStudy":{"id":"`+field+`","name":"Engineering","parentName":null},"jobTitle":null,`+
		`"profession":{"id":"`+profession+`","name":"IT","parentName":null}}`)
}

func TestEducationAndWorkCanBeEmptiedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	full := work(a.option(t, "education_level", "Diploma"), a.option(t, "field_of_study", "Engineering"),
		a.option(t, "profession", "IT"), "Engineer")

	for _, empty := range []string{`{}`, work(nil, nil, nil, nil), work("", "", "", "  ")} {
		expect(t, a.send("PUT", workURL, hafsa, full), http.StatusNoContent, "")
		expect(t, a.send("PUT", workURL, hafsa, empty), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "educationAndWork", emptyWork)
	}
}

func TestAJobTitleHasUpTo80Characters(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	// An Urdu letter is two bytes, but counts as one character.
	expect(t, a.send("PUT", workURL, hafsa, work(nil, nil, nil, strings.Repeat("ح", 80))), http.StatusNoContent, "")
	expectFieldError(t, a.send("PUT", workURL, hafsa, work(nil, nil, nil, strings.Repeat("a", 81))),
		"jobTitle", "Please use up to 80 characters.")

	// Postgres can't save \x00, and a job title is one line.
	expect(t, a.send("PUT", workURL, hafsa, work(nil, nil, nil, "Team\nlead\x00")), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "educationAndWork", strings.Replace(emptyWork, `"jobTitle":null`, `"jobTitle":"Team lead"`, 1))
}

func TestAnAnswerMustBeInItsOwnList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	diploma, masters := a.option(t, "education_level", "Diploma"), a.option(t, "education_level", "Master's")
	civil, civilEngineer := a.option(t, "field_of_study", "Civil"), a.option(t, "profession", "Civil engineer")
	const message = "Please choose one of the options."
	refused := func(field, id string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{field: id})
		expectFieldError(t, a.send("PUT", workURL, hafsa, string(body)), field, message)
	}

	for _, id := range []string{"22222222-2222-4222-8222-222222222222", "not an ID", a.city(t, "Lahore")} {
		refused("educationLevelId", id)
		refused("fieldOfStudyId", id)
		refused("professionId", id)
	}
	refused("educationLevelId", civil)
	refused("fieldOfStudyId", civilEngineer)
	refused("professionId", civil)
	a.expectPart(t, hafsa, "educationAndWork", emptyWork) // nothing was saved

	expect(t, a.send("PUT", workURL, hafsa, work(diploma, civil, civilEngineer, nil)), http.StatusNoContent, "")
	a.exec(t, "UPDATE options SET hidden = true WHERE list = 'education_level'")
	refused("educationLevelId", masters)
	// Users don't see the options under a hidden one either.
	a.exec(t, "UPDATE options SET hidden = true WHERE name = 'Engineering'")
	refused("fieldOfStudyId", a.option(t, "field_of_study", "Chemical"))
	refused("professionId", a.option(t, "profession", "Chemical engineer"))
	// The ones she already has stay allowed.
	expect(t, a.send("PUT", workURL, hafsa, work(diploma, civil, civilEngineer, "Engineer")), http.StatusNoContent, "")
}

func TestAJobTitleHasNoContactDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	expectFieldError(t, a.send("PUT", workURL, hafsa, work(nil, nil, nil, "Tutor, call 0300 1234567")),
		"jobTitle", "Please remove contact details, such as phone numbers, emails and links.")
	a.expectPart(t, hafsa, "educationAndWork", emptyWork)
}

func TestOnlyALoggedInCandidateSavesEducationAndWork(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", workURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", workURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}
