package profiles

import (
	"net/http"
	"testing"
)

const (
	hideProfileURL = "/api/v1/profile/privacy/visibility"
	hideMe         = `{"visibility":"hidden"}`
	showMe         = `{"visibility":"discoverable"}`
)

// expectFindable checks if others can find this profile.
func (a *app) expectFindable(t *testing.T, name string, want bool) {
	t.Helper()
	got := a.query(t, `SELECT count(*)::text FROM discoverable_candidates AS found
		JOIN candidates ON candidates.id = found.id JOIN accounts ON accounts.id = candidates.account_id
		WHERE accounts.email = $1`, name+"@example.com")
	if (got == "1") != want {
		t.Errorf("%s: expected findable %v, got %s profiles", name, want, got)
	}
}

// M5-09, AC-5 and AC-8
func TestACandidateHidesTheirProfileAndShowsItAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.exec(t, "UPDATE candidates SET verification_status = 'verified', approval_status = 'approved'")
	a.expectPrivacyPart(t, hafsa, "profileVisibility", `"discoverable"`)
	a.expectFindable(t, "hafsa", true)

	for range 2 { // the second time nothing changes, which is fine too
		expect(t, a.send("PUT", hideProfileURL, hafsa, hideMe), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "profileVisibility", `"hidden"`)
		a.expectFindable(t, "hafsa", false)
	}
	a.expectPrivacyPart(t, ali, "profileVisibility", `"discoverable"`) // only hers changed
	a.expectFindable(t, "ali", true)

	for range 2 {
		expect(t, a.send("PUT", hideProfileURL, hafsa, showMe), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "profileVisibility", `"discoverable"`)
		a.expectFindable(t, "hafsa", true) // without a new review
	}
}

// M5-09, AC-7
func TestShowingAProfileDoesNotMakeItLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	for _, status := range []string{
		"verification_status = 'expired', approval_status = 'approved'",
		"verification_status = 'verified', approval_status = 'pending'",
	} {
		a.exec(t, "UPDATE candidates SET "+status)
		expect(t, a.send("PUT", hideProfileURL, hafsa, hideMe), http.StatusNoContent, "")
		expect(t, a.send("PUT", hideProfileURL, hafsa, showMe), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "profileVisibility", `"discoverable"`)
		a.expectFindable(t, "hafsa", false)
	}
}

// M5-09
func TestProfileVisibilityMustBeOneOfTheOptions(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	expect(t, a.send("PUT", hideProfileURL, hafsa, hideMe), http.StatusNoContent, "")

	for _, body := range []string{
		`{"visibility":"found_match"}`, // has its own endpoint (M5-10)
		`{"visibility":"Hidden"}`, `{"visibility":""}`, `{"visibility":null}`, `{}`,
	} {
		expectFieldError(t, a.send("PUT", hideProfileURL, hafsa, body), "visibility", chooseOption)
	}
	a.expectPrivacyPart(t, hafsa, "profileVisibility", `"hidden"`) // never shown by accident
}
