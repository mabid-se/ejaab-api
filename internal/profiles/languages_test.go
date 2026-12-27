package profiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	languagesURL   = "/api/v1/profile/languages-and-height"
	emptyLanguages = `{"heightCm":null,"languages":[]}`
)

// spoken is one language in a request. An answer can also be nil.
func spoken(id, level any) map[string]any {
	return map[string]any{"languageId": id, "level": level}
}

// languages writes a request with this height and these languages.
func languages(height any, list ...map[string]any) string {
	text, _ := json.Marshal(map[string]any{"languages": list, "heightCm": height}) // simple values like these always work
	return string(text)
}

func TestACandidateSavesTheirLanguagesAndHeight(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	urdu, english, punjabi := a.option(t, "language", "Urdu"), a.option(t, "language", "English"), a.option(t, "language", "Punjabi")
	a.expectPart(t, hafsa, "languagesAndHeight", emptyLanguages)

	expect(t, a.send("PUT", languagesURL, ali, languages(180, spoken(urdu, "basic"))), http.StatusNoContent, "")
	expect(t, a.send("PUT", languagesURL, hafsa, languages(163, spoken(urdu, "native"), spoken(english, "fluent"))),
		http.StatusNoContent, "")
	a.expectPart(t, hafsa, "languagesAndHeight", `{"heightCm":163,"languages":[`+
		`{"languageId":"`+english+`","level":"fluent","name":"English"},`+
		`{"languageId":"`+urdu+`","level":"native","name":"Urdu"}]}`)

	// The new list replaces the old one.
	expect(t, a.send("PUT", languagesURL, hafsa, languages(164, spoken(punjabi, "conversational"), spoken(urdu, "fluent"))),
		http.StatusNoContent, "")
	a.expectPart(t, hafsa, "languagesAndHeight", `{"heightCm":164,"languages":[`+
		`{"languageId":"`+punjabi+`","level":"conversational","name":"Punjabi"},`+
		`{"languageId":"`+urdu+`","level":"fluent","name":"Urdu"}]}`)

	// Ali's own answers are still there, and none of these is needed to go live.
	a.expectPart(t, ali, "languagesAndHeight",
		`{"heightCm":180,"languages":[{"languageId":"`+urdu+`","level":"basic","name":"Urdu"}]}`)
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)
}

func TestLanguagesAndHeightCanBeEmptiedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	full := languages(163, spoken(a.option(t, "language", "Urdu"), "native"))

	for _, empty := range []string{`{}`, `{"languages":null,"heightCm":null}`, `{"languages":[]}`} {
		expect(t, a.send("PUT", languagesURL, hafsa, full), http.StatusNoContent, "")
		expect(t, a.send("PUT", languagesURL, hafsa, empty), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "languagesAndHeight", emptyLanguages)
	}
}

func TestOnlyALoggedInCandidateSavesLanguagesAndHeight(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", languagesURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", languagesURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}

func TestAHeightIsAWholeNumberFrom120To230(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	urdu := a.option(t, "language", "Urdu")

	for _, height := range []any{119, 231, 0, -163, 163.5, 119.9, 230.1, 1e300} {
		expectFieldError(t, a.send("PUT", languagesURL, hafsa, languages(height, spoken(urdu, "native"))),
			"heightCm", "Please enter a height from 120 to 230 cm.")
	}
	a.expectPart(t, hafsa, "languagesAndHeight", emptyLanguages) // the language was not saved either

	for _, height := range []int{120, 230} {
		expect(t, a.send("PUT", languagesURL, hafsa, languages(height)), http.StatusNoContent, "")
	}
}

func TestLanguagesMustBeUpTo10DifferentOnesFromTheListWithALevel(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	urdu, english, arabic := a.option(t, "language", "Urdu"), a.option(t, "language", "English"), a.option(t, "language", "Arabic")
	refused := func(list ...map[string]any) {
		t.Helper()
		expectFieldError(t, a.send("PUT", languagesURL, hafsa, languages(163, list...)),
			"languages", "Please choose up to 10 different languages, each with a level.")
	}

	refused(spoken(urdu, "native"), spoken(urdu, "native"))
	refused(spoken(urdu, "native"), spoken(strings.ToUpper(urdu), "basic")) // the same ID in capitals
	for _, level := range []any{"expert", "Native", "", nil} {
		refused(spoken(urdu, level))
	}
	for _, id := range []any{"22222222-2222-4222-8222-222222222222", "not an ID", "", nil, a.option(t, "profession", "IT")} {
		refused(spoken(urdu, "native"), spoken(id, "fluent"))
	}
	var eleven []map[string]any
	for _, name := range []string{"Arabic", "Balochi", "Dutch", "English", "French", "German", "Hindi", "Pashto", "Punjabi", "Sindhi", "Urdu"} {
		eleven = append(eleven, spoken(a.option(t, "language", name), "basic"))
	}
	refused(eleven...)
	a.expectPart(t, hafsa, "languagesAndHeight", emptyLanguages) // nothing was saved
	expect(t, a.send("PUT", languagesURL, hafsa, languages(163, eleven[:10]...)), http.StatusNoContent, "")

	// The ones she already has stay allowed after they are hidden, but not a new one.
	expect(t, a.send("PUT", languagesURL, hafsa, languages(163, spoken(urdu, "native"), spoken(english, "fluent"))),
		http.StatusNoContent, "")
	a.exec(t, "UPDATE options SET hidden = true WHERE list = 'language'")
	refused(spoken(urdu, "native"), spoken(arabic, "basic"))
	expect(t, a.send("PUT", languagesURL, hafsa, languages(163, spoken(urdu, "fluent"), spoken(english, "fluent"))),
		http.StatusNoContent, "")
}
