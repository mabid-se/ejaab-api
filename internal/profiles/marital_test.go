package profiles

import (
	"net/http"
	"strings"
	"testing"
)

const (
	maritalURL   = "/api/v1/profile/marital-status-and-children"
	emptyMarital = `{"acceptPartnerWithChildren":null,"childrenLiveWithMe":null,"futureChildren":null,"hasChildren":null,"maritalStatus":null}`
)

func TestACandidateSavesTheirMaritalStatusAndChildren(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPart(t, hafsa, "maritalStatusAndChildren", emptyMarital)

	expect(t, a.send("PUT", maritalURL, hafsa, `{"maritalStatus":"divorced","hasChildren":true,"childrenLiveWithMe":false,`+
		`"futureChildren":"want","acceptPartnerWithChildren":"yes"}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "maritalStatusAndChildren", `{"acceptPartnerWithChildren":"yes","childrenLiveWithMe":false,`+
		`"futureChildren":"want","hasChildren":true,"maritalStatus":"divorced"}`)
	a.expectPart(t, ali, "maritalStatusAndChildren", emptyMarital) // only her own profile changed
}

func TestMaritalStatusIsNeededToGoLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	expect(t, a.send("PUT", maritalURL, hafsa, `{"hasChildren":false}`), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)

	expect(t, a.send("PUT", maritalURL, hafsa, `{"maritalStatus":"never_married"}`), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","sect","photo"]`)
}

func TestMaritalStatusAndChildrenMustBeInTheList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	allowed := map[string][]string{
		"maritalStatus":             {"never_married", "divorced", "widowed", "annulled", "divorce_in_progress"},
		"futureChildren":            {"want", "dont_want", "open"},
		"acceptPartnerWithChildren": {"yes", "no", "open"},
	}
	for field, answers := range allowed {
		for _, answer := range answers {
			expect(t, a.send("PUT", maritalURL, hafsa, `{"`+field+`":"`+answer+`"}`), http.StatusNoContent, "")
		}
	}

	expect(t, a.send("PUT", maritalURL, hafsa, `{}`), http.StatusNoContent, "") // also empties every answer
	for field := range allowed {
		for _, answer := range []string{"married", "separated", "Open", " "} {
			expectFieldError(t, a.send("PUT", maritalURL, hafsa, `{"hasChildren":true,"`+field+`":"`+answer+`"}`), field, chooseOption)
		}
	}
	a.expectPart(t, hafsa, "maritalStatusAndChildren", emptyMarital) // nothing was saved
}

func TestChildrenLiveWithMeNeedsChildren(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")

	for _, body := range []string{
		`{"maritalStatus":"widowed","hasChildren":false,"childrenLiveWithMe":true}`,
		`{"maritalStatus":"widowed","hasChildren":false,"childrenLiveWithMe":false}`,
		`{"maritalStatus":"widowed","hasChildren":null,"childrenLiveWithMe":true}`,
		`{"maritalStatus":"widowed","childrenLiveWithMe":true}`,
	} {
		expectFieldError(t, a.send("PUT", maritalURL, ali, body), "childrenLiveWithMe", "Please first say that you have children.")
	}
	a.expectPart(t, ali, "maritalStatusAndChildren", emptyMarital) // the marital status was not saved either
}

func TestSayingNoChildrenRemovesTheLiveWithMeAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "ali", "male")
	expect(t, a.send("PUT", maritalURL, ali, `{"hasChildren":true,"childrenLiveWithMe":true}`), http.StatusNoContent, "")

	expect(t, a.send("PUT", maritalURL, ali, `{"hasChildren":false}`), http.StatusNoContent, "")

	a.expectPart(t, ali, "maritalStatusAndChildren", `{"acceptPartnerWithChildren":null,"childrenLiveWithMe":null,`+
		`"futureChildren":null,"hasChildren":false,"maritalStatus":null}`)
}

func TestNothingElseAboutAChildIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	expect(t, a.send("PUT", maritalURL, hafsa, `{"hasChildren":true,"childName":"Zaynab","childAge":7,`+
		`"children":[{"name":"Zaynab","age":7}]}`), http.StatusNoContent, "")

	a.expectPart(t, hafsa, "maritalStatusAndChildren", `{"acceptPartnerWithChildren":null,"childrenLiveWithMe":null,`+
		`"futureChildren":null,"hasChildren":true,"maritalStatus":null}`)
	if row := a.query(t, "SELECT candidates::text FROM candidates"); strings.Contains(row, "Zaynab") {
		t.Errorf("the child's name was saved: %s", row)
	}
}

func TestOnlyALoggedInCandidateSavesMaritalStatus(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", maritalURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", maritalURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}
