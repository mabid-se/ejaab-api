package profiles

import (
	"net/http"
	"testing"
)

const (
	familyURL   = "/api/v1/profile/family-and-relocation"
	emptyFamily = `{"familyRole":null,"livingArrangement":null,"relocation":null,"relocationCountries":[]}`
)

func TestACandidateSavesTheirFamilyRoleAndRelocation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPart(t, hafsa, "familyAndRelocation", emptyFamily)

	expect(t, a.send("PUT", familyURL, hafsa, `{"familyRole":"joint_decision","livingArrangement":"separate_home",`+
		`"relocation":"either"}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "familyAndRelocation", `{"familyRole":"joint_decision","livingArrangement":"separate_home",`+
		`"relocation":"either","relocationCountries":[]}`)
	a.expectPart(t, ali, "familyAndRelocation", emptyFamily) // only her own profile changed
	// All of them are optional, so none is missing.
	a.expectPart(t, ali, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)
}

func TestFamilyAndRelocationMustBeInTheList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	allowed := map[string][]string{
		"familyRole":        {"independent", "family_input", "joint_decision", "family_leads"},
		"livingArrangement": {"separate_home", "with_my_family", "with_partners_family", "flexible"},
		"relocation":        {"willing", "partner_must_relocate", "either", "open_to_discussing"},
	}
	for field, answers := range allowed {
		for _, answer := range answers {
			expect(t, a.send("PUT", familyURL, hafsa, `{"`+field+`":"`+answer+`"}`), http.StatusNoContent, "")
		}
	}

	expect(t, a.send("PUT", familyURL, hafsa, `{}`), http.StatusNoContent, "") // also empties every answer
	for field := range allowed {
		for _, answer := range []string{"no_preference", "Flexible", " "} {
			expectFieldError(t, a.send("PUT", familyURL, hafsa, `{"`+field+`":"`+answer+`"}`), field, chooseOption)
		}
	}
	a.expectPart(t, hafsa, "familyAndRelocation", emptyFamily) // nothing was saved
}

func TestRelocationCanBeLimitedToCountries(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")
	const twenty = `"AE","AU","BD","BH","CA","DE","ES","FR","GB","IE","IT","KW","MY","NL","OM","PK","QA","SA","TR","US"`

	for _, countries := range []string{`"PK","AE"`, twenty, ``} { // the last one is an empty list: no limit
		expect(t, a.send("PUT", familyURL, ali, `{"relocation":"willing","relocationCountries":[`+countries+`]}`), http.StatusNoContent, "")
		a.expectPart(t, ali, "familyAndRelocation", `{"familyRole":null,"livingArrangement":null,"relocation":"willing",`+
			`"relocationCountries":[`+countries+`]}`)
	}

	for _, body := range []string{
		`{"familyRole":"independent","relocationCountries":["PK"]}`,
		`{"familyRole":"independent","relocation":null,"relocationCountries":["PK"]}`,
		`{"familyRole":"independent","relocation":"willing","relocationCountries":[` + twenty + `,"NZ"]}`,
		`{"familyRole":"independent","relocation":"willing","relocationCountries":["PK","AE","PK"]}`,
		`{"familyRole":"independent","relocation":"willing","relocationCountries":["ZZ"]}`,
		`{"familyRole":"independent","relocation":"willing","relocationCountries":["pk"]}`,
		`{"familyRole":"independent","relocation":"willing","relocationCountries":[""]}`,
	} {
		expectFieldError(t, a.send("PUT", familyURL, ali, body), "relocationCountries",
			"Please answer the relocation question and choose up to 20 countries.")
	}
	// Nothing was saved, also not the family role.
	a.expectPart(t, ali, "familyAndRelocation", `{"familyRole":null,"livingArrangement":null,"relocation":"willing","relocationCountries":[]}`)
}

func TestAFamilyAnswerThatIsNotSentBecomesEmpty(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	const all = `{"familyRole":"family_input","livingArrangement":"flexible","relocation":"willing","relocationCountries":["PK"]}`

	for _, nothing := range []string{`{}`, `{"familyRole":null,"livingArrangement":null,"relocation":null,"relocationCountries":null}`} {
		expect(t, a.send("PUT", familyURL, hafsa, all), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "familyAndRelocation", all)

		expect(t, a.send("PUT", familyURL, hafsa, nothing), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "familyAndRelocation", emptyFamily)
	}
}

func TestOnlyALoggedInCandidateSavesFamilyAndRelocation(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", familyURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", familyURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}
