package profiles

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	religionURL   = "/api/v1/profile/religion"
	emptyReligion = `{"beard":null,"halalDiet":null,"hijab":null,"madhhab":null,"movement":null,"practice":null,"prayer":null,"sect":null}`
	chooseOption  = "Please choose one of the options."
)

// religion writes a request with these answers. The others are left out.
func religion(answers map[string]any) string {
	text, _ := json.Marshal(answers) // simple values like these always work
	return string(text)
}

func TestACandidateSavesTheirReligiousPractice(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPart(t, hafsa, "religion", emptyReligion)

	expect(t, a.send("PUT", religionURL, hafsa, `{"practice":"practising","prayer":"always","hijab":"niqab",`+
		`"halalDiet":"strictly_halal","sect":"sunni","movement":"deobandi","madhhab":"hanafi"}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "religion", `{"beard":null,"halalDiet":"strictly_halal","hijab":"niqab","madhhab":"hanafi",`+
		`"movement":"deobandi","practice":"practising","prayer":"always","sect":"sunni"}`)
	a.expectPart(t, ali, "religion", emptyReligion) // only her own profile changed

	// "No beard" is an answer too, not an empty one.
	expect(t, a.send("PUT", religionURL, ali, `{"beard":false}`), http.StatusNoContent, "")
	a.expectPart(t, ali, "religion",
		`{"beard":false,"halalDiet":null,"hijab":null,"madhhab":null,"movement":null,"practice":null,"prayer":null,"sect":null}`)
}

func TestOnlySectIsNeededToGoLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	expect(t, a.send("PUT", religionURL, hafsa, `{"practice":"practising"}`), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)

	// "Prefer not to say" is an answer.
	expect(t, a.send("PUT", religionURL, hafsa, `{"sect":"prefer_not_to_say"}`), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","photo"]`)
}

func TestReligiousPracticeCanBeEmptiedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	for _, empty := range []string{`{}`, `{"practice":null,"prayer":null,"hijab":null,"beard":null,"halalDiet":null,` +
		`"sect":null,"movement":null,"madhhab":null}`} {
		expect(t, a.send("PUT", religionURL, hafsa, `{"hijab":"hijab","sect":"shia","movement":"twelver"}`), http.StatusNoContent, "")
		expect(t, a.send("PUT", religionURL, hafsa, empty), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "religion", emptyReligion)
	}
}

func TestOnlyALoggedInCandidateSavesReligiousPractice(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", religionURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", religionURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}

func TestHijabIsOnlyForWomenAndBeardOnlyForMen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")

	expectFieldError(t, a.send("PUT", religionURL, ali, `{"sect":"sunni","hijab":"neither"}`), "hijab", chooseOption)
	for _, beard := range []bool{true, false} {
		expectFieldError(t, a.send("PUT", religionURL, hafsa, religion(map[string]any{"sect": "sunni", "beard": beard})),
			"beard", chooseOption)
	}
	a.expectPart(t, ali, "religion", emptyReligion) // the sect was not saved either
	a.expectPart(t, hafsa, "religion", emptyReligion)
}

func TestAMovementMustFitTheSect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	send := func(sect, movement any) *httptest.ResponseRecorder {
		return a.send("PUT", religionURL, hafsa, religion(map[string]any{"sect": sect, "movement": movement}))
	}
	saved := func(sect, movement any) {
		t.Helper()
		expect(t, send(sect, movement), http.StatusNoContent, "")
	}
	refused := func(sect, movement any) {
		t.Helper()
		expectFieldError(t, send(sect, movement), "movement", chooseOption)
	}

	for _, movement := range []string{"deobandi", "barelvi", "ahl_e_hadith_salafi"} {
		saved("sunni", movement)
		refused("shia", movement)
	}
	for _, movement := range []string{"twelver", "ismaili", "bohra"} {
		saved("shia", movement)
		refused("sunni", movement)
	}
	saved("sunni", "other")
	saved("shia", "other")
	for _, sect := range []any{"just_muslim", "other", "prefer_not_to_say", nil} {
		refused(sect, "deobandi")
		refused(sect, "other")
	}
}

func TestChangingTheSectRemovesTheOldMovement(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	expect(t, a.send("PUT", religionURL, hafsa, `{"sect":"sunni","movement":"barelvi"}`), http.StatusNoContent, "")

	expect(t, a.send("PUT", religionURL, hafsa, `{"sect":"shia"}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "religion",
		`{"beard":null,"halalDiet":null,"hijab":null,"madhhab":null,"movement":null,"practice":null,"prayer":null,"sect":"shia"}`)
}

func TestReligiousAnswersMustBeInTheList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	allowed := map[string][]string{
		"practice":  {"very_practising", "practising", "moderately_practising", "not_practising", "prefer_not_to_say"},
		"prayer":    {"always", "usually", "sometimes", "rarely", "prefer_not_to_say"},
		"hijab":     {"hijab", "niqab", "neither"},
		"halalDiet": {"strictly_halal", "mostly", "not_particular"},
		"sect":      {"sunni", "shia", "just_muslim", "other", "prefer_not_to_say"},
		"madhhab":   {"hanafi", "shafii", "maliki", "hanbali", "jafari", "other"},
	}
	for field, answers := range allowed {
		for _, answer := range answers {
			expect(t, a.send("PUT", religionURL, hafsa, religion(map[string]any{field: answer})), http.StatusNoContent, "")
		}
	}

	expect(t, a.send("PUT", religionURL, hafsa, `{}`), http.StatusNoContent, "")
	for field := range allowed {
		for _, answer := range []string{"ahmadi", "Other", " "} {
			expectFieldError(t, a.send("PUT", religionURL, hafsa, religion(map[string]any{field: answer})), field, chooseOption)
		}
	}
	expectFieldError(t, a.send("PUT", religionURL, hafsa, `{"sect":"sunni","movement":"ahmadi"}`), "movement", chooseOption)
	a.expectPart(t, hafsa, "religion", emptyReligion) // nothing was saved
}
