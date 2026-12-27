package profiles

import (
	"net/http"
	"testing"
)

const (
	careerURL   = "/api/v1/profile/career-and-lifestyle"
	emptyCareer = `{"careerPlan":null,"marriageTimeline":null,"partnerCareer":null,"revert":null,"smoking":null}`
)

func TestACandidateSavesTheirCareerAndLifestyle(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPart(t, hafsa, "careerAndLifestyle", emptyCareer)

	expect(t, a.send("PUT", careerURL, hafsa, `{"careerPlan":"continue_working","partnerCareer":"no_preference",`+
		`"marriageTimeline":"6_to_12_months","revert":false,"smoking":"never"}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "careerAndLifestyle", `{"careerPlan":"continue_working","marriageTimeline":"6_to_12_months",`+
		`"partnerCareer":"no_preference","revert":false,"smoking":"never"}`)
	a.expectPart(t, ali, "careerAndLifestyle", emptyCareer) // only her own profile changed
	// All of them are optional, so none is missing.
	a.expectPart(t, ali, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)
}

func TestCareerAndLifestyleMustBeInTheList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "ali", "male"), a.candidate(t, "hafsa", "female")

	allowed := map[string][]string{
		"careerPlan":       {"continue_working", "flexible", "plan_to_stop", "not_working"},
		"partnerCareer":    {"continue", "flexible", "prefer_not_working", "no_preference"},
		"marriageTimeline": {"within_6_months", "6_to_12_months", "1_to_2_years", "not_sure"},
		"smoking":          {"never", "occasionally", "regularly", "trying_to_quit"},
	}
	for _, person := range []string{ali, hafsa} { // men and women may use every answer
		for field, answers := range allowed {
			for _, answer := range answers {
				expect(t, a.send("PUT", careerURL, person, `{"`+field+`":"`+answer+`"}`), http.StatusNoContent, "")
			}
		}
	}

	expect(t, a.send("PUT", careerURL, hafsa, `{}`), http.StatusNoContent, "") // also empties every answer
	for field := range allowed {
		for _, answer := range []string{"sometimes", "Flexible", " "} {
			expectFieldError(t, a.send("PUT", careerURL, hafsa, `{"revert":true,"`+field+`":"`+answer+`"}`), field, chooseOption)
		}
	}
	if res := a.send("PUT", careerURL, hafsa, `{"smoking":"never","revert":"maybe"}`); res.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d %s", res.Code, res.Body)
	}
	a.expectPart(t, hafsa, "careerAndLifestyle", emptyCareer) // nothing was saved
}

func TestACareerAnswerThatIsNotSentBecomesEmpty(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	const all = `{"careerPlan":"flexible","marriageTimeline":"not_sure","partnerCareer":"continue","revert":true,"smoking":"trying_to_quit"}`

	for _, nothing := range []string{`{}`, emptyCareer} {
		expect(t, a.send("PUT", careerURL, hafsa, all), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "careerAndLifestyle", all)

		expect(t, a.send("PUT", careerURL, hafsa, nothing), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "careerAndLifestyle", emptyCareer)
	}
}

func TestOnlyALoggedInCandidateSavesCareerAndLifestyle(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", careerURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", careerURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}
