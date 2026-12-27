package profiles

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	privacyURL     = "/api/v1/profile/privacy"
	invitationsURL = "/api/v1/profile/privacy/invitations"
	anyoneVerified = `{"whoCanInvite":"anyone_verified"}`
	meetsMandatory = `{"whoCanInvite":"meets_mandatory"}`

	photoPrivacyURL = "/api/v1/profile/privacy/photos"
	openAlbum       = `{"albumVisibility":"verified_users","blurUntilAccepted":false}` // the starting value
)

// expectPrivacy opens the privacy settings. The two parts are JSON, as in the requests.
func (a *app) expectPrivacy(t *testing.T, token, whoCanInvite, photos string) {
	t.Helper()
	expect(t, a.send("GET", privacyURL, token, ""), http.StatusOK,
		`{"photos":`+photos+`,`+strings.TrimPrefix(whoCanInvite, "{"))
}

func TestOnlyPeopleWhoMeetTheMandatoryPreferencesCanInviteAtFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	a.expectPrivacy(t, a.candidate(t, "hafsa", "female"), meetsMandatory, openAlbum)
}

func TestACandidateChoosesWhoCanInviteThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")

	expect(t, a.send("PUT", invitationsURL, ali, anyoneVerified), http.StatusNoContent, "")
	a.expectPrivacy(t, ali, anyoneVerified, openAlbum)
	a.expectPrivacy(t, hafsa, meetsMandatory, openAlbum) // only his own changed

	expect(t, a.send("PUT", invitationsURL, ali, meetsMandatory), http.StatusNoContent, "")
	a.expectPrivacy(t, ali, meetsMandatory, openAlbum)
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
	a.expectPrivacy(t, hafsa, anyoneVerified, openAlbum)
}

func TestACandidateChoosesWhoSeesTheAlbumAndBlursThePhotos(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")

	for _, choice := range []string{
		`{"albumVisibility":"accepted_connections","blurUntilAccepted":true}`,
		`{"albumVisibility":"only_me","blurUntilAccepted":false}`,
		openAlbum,
		`{"albumVisibility":"verified_users","blurUntilAccepted":true}`,
	} {
		expect(t, a.send("PUT", photoPrivacyURL, hafsa, choice), http.StatusNoContent, "")
		a.expectPrivacy(t, hafsa, meetsMandatory, choice)
	}
	a.expectPrivacy(t, ali, meetsMandatory, openAlbum) // only hers changed
}

func TestTheAlbumNeedsAKnownLevelAndABlurAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	// Not the starting values, so this also proves that no answer doesn't reset them.
	const strict = `{"albumVisibility":"accepted_connections","blurUntilAccepted":true}`
	expect(t, a.send("PUT", photoPrivacyURL, hafsa, strict), http.StatusNoContent, "")

	for _, body := range []string{
		`{"albumVisibility":"public","blurUntilAccepted":false}`, `{"albumVisibility":"Only_Me","blurUntilAccepted":false}`,
		`{"albumVisibility":"selected_users","blurUntilAccepted":false}`, // comes with M4-04
		`{"albumVisibility":"","blurUntilAccepted":false}`, `{"albumVisibility":null,"blurUntilAccepted":false}`,
		`{"blurUntilAccepted":false}`, `{}`,
	} {
		expectFieldError(t, a.send("PUT", photoPrivacyURL, hafsa, body), "albumVisibility", chooseOption)
	}
	for _, body := range []string{
		`{"albumVisibility":"only_me"}`, `{"albumVisibility":"only_me","blurUntilAccepted":null}`,
	} {
		expectFieldError(t, a.send("PUT", photoPrivacyURL, hafsa, body), "blurUntilAccepted", chooseOption)
	}
	a.expectPrivacy(t, hafsa, meetsMandatory, strict)
}

func TestOnlyALoggedInCandidateHasPrivacySettings(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "farhan", "representative")} {
		expect(t, a.send("GET", privacyURL, token, ""), http.StatusConflict, noProfile)
		expect(t, a.send("PUT", invitationsURL, token, anyoneVerified), http.StatusConflict, noProfile)
		expect(t, a.send("PUT", photoPrivacyURL, token, openAlbum), http.StatusConflict, noProfile)
	}
	for _, res := range []*httptest.ResponseRecorder{
		a.send("GET", privacyURL, "", ""), a.send("PUT", invitationsURL, "", anyoneVerified),
		a.send("PUT", photoPrivacyURL, "", openAlbum),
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
	expect(t, a.send("PUT", photoPrivacyURL, hafsa, openAlbum), http.StatusInternalServerError, general)
}
