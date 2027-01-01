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

	chatPrivacyURL  = "/api/v1/profile/privacy/chat"
	photoPrivacyURL = "/api/v1/profile/privacy/photos"
	openAlbum       = `{"albumVisibility":"verified_users","blurUntilAccepted":false}` // the starting value
)

// expectPrivacyPart opens the privacy settings and checks one part of them, written
// as JSON with its keys in alphabetical order.
func (a *app) expectPrivacyPart(t *testing.T, token, part, want string) {
	t.Helper()
	a.expectPartOf(t, privacyURL, token, part, want)
}

// expectPrivacy checks who can invite and the photo settings, written as in the requests.
func (a *app) expectPrivacy(t *testing.T, token, whoCanInvite, photos string) {
	t.Helper()
	a.expectPrivacyPart(t, token, "whoCanInvite", strings.TrimSuffix(strings.TrimPrefix(whoCanInvite, `{"whoCanInvite":`), "}"))
	a.expectPrivacyPart(t, token, "photos", photos)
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
		`{"albumVisibility":"Selected users","blurUntilAccepted":false}`, // the name in the app, not the level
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

// M6-02: AC-8, and the switch of AC-3 and AC-5. M6-03: the switch of AC-3
func TestTheChatSwitchesAreOnUntilTheCandidateSwitchesThemOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	const bothOn = `{"onlineStatus":true,"readReceipts":true}`
	a.expectPrivacyPart(t, hafsa, "chat", bothOn)

	for _, body := range []string{
		`{"onlineStatus":true,"readReceipts":false}`, `{"onlineStatus":false,"readReceipts":true}`, `{"onlineStatus":false,"readReceipts":false}`,
	} {
		expect(t, a.send("PUT", chatPrivacyURL, hafsa, body), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "chat", body)
	}
	a.expectPrivacyPart(t, ali, "chat", bothOn) // only hers changed

	// Never switched on by accident.
	for body, field := range map[string]string{
		`{}`: "readReceipts", `{"onlineStatus":true}`: "readReceipts", `{"onlineStatus":true,"readReceipts":null}`: "readReceipts",
		`{"readReceipts":true}`: "onlineStatus", `{"onlineStatus":null,"readReceipts":true}`: "onlineStatus",
	} {
		expectFieldError(t, a.send("PUT", chatPrivacyURL, hafsa, body), field, chooseOption)
	}
	a.expectPrivacyPart(t, hafsa, "chat", `{"onlineStatus":false,"readReceipts":false}`)

	expect(t, a.send("PUT", chatPrivacyURL, hafsa, bothOn), http.StatusNoContent, "")
	a.expectPrivacyPart(t, hafsa, "chat", bothOn)
}

// changes are right requests, one for each address that changes a privacy setting.
var changes = []struct{ method, url, body string }{
	{"PUT", invitationsURL, anyoneVerified},
	{"PUT", photoPrivacyURL, openAlbum},
	{"PUT", fieldPrivacyURL, `{"smoking":"only_me"}`},
	{"PUT", namePrivacyURL, `{"firstNameOnly":true}`},
	{"PUT", chatPrivacyURL, `{"readReceipts":false,"onlineStatus":false}`},
	{"PUT", hideProfileURL, hideMe},
	{"PUT", "/api/v1/profile/found-match", `{"storyConsent":false}`},
	{"PUT", phoneURL, privatePhone},
	{"DELETE", phoneURL, ""},
}

func TestOnlyALoggedInCandidateHasPrivacySettings(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "farhan", "representative")} {
		expect(t, a.send("GET", privacyURL, token, ""), http.StatusConflict, noProfile)
		for _, change := range changes {
			expect(t, a.send(change.method, change.url, token, change.body), http.StatusConflict, noProfile)
		}
	}
	answers := []*httptest.ResponseRecorder{a.send("GET", privacyURL, "", "")}
	for _, change := range changes {
		answers = append(answers, a.send(change.method, change.url, "", change.body))
	}
	for _, res := range answers {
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
	for _, change := range changes {
		expect(t, a.send(change.method, change.url, hafsa, change.body), http.StatusInternalServerError, general)
	}
}
