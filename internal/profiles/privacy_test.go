package profiles

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	privacyURL     = "/api/v1/profile/privacy"
	invitationsURL = "/api/v1/profile/privacy/invitations"
	anyoneVerified = `{"whoCanInvite":"anyone_verified"}`
	meetsMandatory = `{"whoCanInvite":"meets_mandatory"}`
)

func TestOnlyPeopleWhoMeetTheMandatoryPreferencesCanInviteAtFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("GET", privacyURL, a.candidate(t, "hafsa", "female"), ""), http.StatusOK, meetsMandatory)
}

func TestACandidateChoosesWhoCanInviteThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")

	expect(t, a.send("PUT", invitationsURL, ali, anyoneVerified), http.StatusNoContent, "")
	expect(t, a.send("GET", privacyURL, ali, ""), http.StatusOK, anyoneVerified)
	expect(t, a.send("GET", privacyURL, hafsa, ""), http.StatusOK, meetsMandatory) // only his own changed

	expect(t, a.send("PUT", invitationsURL, ali, meetsMandatory), http.StatusNoContent, "")
	expect(t, a.send("GET", privacyURL, ali, ""), http.StatusOK, meetsMandatory)
}

func TestWhoCanInviteMustBeOneOfTheOptions(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	// Not the starting value, so this also proves that no answer doesn't reset it.
	expect(t, a.send("PUT", invitationsURL, hafsa, anyoneVerified), http.StatusNoContent, "")

	for _, body := range []string{
		`{"whoCanInvite":"nobody"}`, `{"whoCanInvite":"Meets_Mandatory"}`,
		`{"whoCanInvite":""}`, `{"whoCanInvite":null}`, `{}`,
	} {
		expectFieldError(t, a.send("PUT", invitationsURL, hafsa, body), "whoCanInvite", chooseOption)
	}
	expect(t, a.send("GET", privacyURL, hafsa, ""), http.StatusOK, anyoneVerified)
}

func TestOnlyALoggedInCandidateHasPrivacySettings(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "farhan", "representative")} {
		expect(t, a.send("GET", privacyURL, token, ""), http.StatusConflict, noProfile)
		expect(t, a.send("PUT", invitationsURL, token, anyoneVerified), http.StatusConflict, noProfile)
	}
	for _, res := range []*httptest.ResponseRecorder{
		a.send("GET", privacyURL, "", ""), a.send("PUT", invitationsURL, "", anyoneVerified),
	} {
		if res.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d %s", res.Code, res.Body)
		}
	}
}

func TestAProblemInTheDatabaseGivesAGeneralErrorForPrivacy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.pool.Close()

	const general = `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`
	expect(t, a.send("GET", privacyURL, hafsa, ""), http.StatusInternalServerError, general)
	expect(t, a.send("PUT", invitationsURL, hafsa, anyoneVerified), http.StatusInternalServerError, general)
}
