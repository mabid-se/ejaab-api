package invitations

import (
	"encoding/json"
	"net/http"
	"testing"
)

// setVisibility hides the own profile, or shows it again.
func (a *app) setVisibility(t *testing.T, token, visibility string) {
	t.Helper()
	res := a.send("PUT", "/api/v1/profile/privacy/visibility", token, `{"visibility":"`+visibility+`"}`)
	expect(t, res, http.StatusNoContent, "")
}

// expectClosed checks that someone can't open this profile.
func (a *app) expectClosed(t *testing.T, token, name string) {
	t.Helper()
	expect(t, a.send("GET", "/api/v1/candidates/"+a.id(t, name), token, ""), http.StatusNotFound, notAvailable)
}

// M5-09, AC-1 and AC-5
func TestNobodyNewFindsAHiddenProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.choose(t, ali, "Hafsa", "shortlist")
	a.expectFound(t, recommendationsURL, ali, "Hafsa", "Sara") // the set of today is made before she hides

	a.setVisibility(t, hafsa, "hidden")
	a.expectFound(t, searchURL, ali, "Sara")
	a.expectFound(t, recommendationsURL, ali, "Sara")
	a.expectFound(t, shortlistURL, ali)
	a.expectClosed(t, ali, "Hafsa")
	expect(t, a.inviteID(ali, a.id(t, "Hafsa")), http.StatusNotFound, notAvailable)

	a.setVisibility(t, hafsa, "discoverable")
	a.expectFound(t, searchURL, ali, "Hafsa", "Sara")
	a.expectFound(t, recommendationsURL, ali, "Hafsa", "Sara")
	a.expectFound(t, shortlistURL, ali, "Hafsa")
	a.expectCanInvite(t, ali, "Hafsa", true)
}

// M5-09, AC-2
func TestConnectedPeopleStillOpenAHiddenProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Hafsa", "female")
	a.exec(t, "UPDATE candidates SET first_name_only = true")
	connection := a.connect(t, ali, hafsa, "Hafsa")

	for _, visibility := range []string{"hidden", "found_match"} { // found_match gets its endpoint in M5-10
		a.change(t, "Hafsa", "profile_visibility = '"+visibility+"'")
		a.expectSurname(t, ali, "Hafsa", true) // everything as before
		a.expectConnections(t, ali, "Hafsa")
		a.expectConnections(t, hafsa, "Ali")
		a.expectHistory(t, ali, "invitation_accepted Hafsa", "invitation_sent Hafsa by Ali Khan")
		a.expectFound(t, searchURL, ali)
		a.expectClosed(t, bilal, "Hafsa")
	}

	// The profile must still be live, and only an open connection counts.
	for _, c := range []struct{ gone, back string }{
		{"verification_status = 'expired'", "verification_status = 'verified'"},
		{"approval_status = 'pending'", "approval_status = 'approved'"},
		{"deleted_at = now()", "deleted_at = NULL"},
	} {
		a.change(t, "Hafsa", c.gone)
		a.expectClosed(t, ali, "Hafsa")
		a.expectConnections(t, ali)
		a.change(t, "Hafsa", c.back)
	}
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'hafsa@example.com'")
	a.expectClosed(t, ali, "Hafsa")
	a.exec(t, "UPDATE accounts SET deleted_at = NULL")
	a.expectSurname(t, ali, "Hafsa", true)

	expect(t, a.end(ali, connection), http.StatusNoContent, "")
	a.expectClosed(t, ali, "Hafsa")
}

// M5-09: a block counts, whatever else there is between the two.
func TestABlockAlsoCountsForAHiddenConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.connect(t, ali, hafsa, "Hafsa")
	a.setVisibility(t, hafsa, "hidden")
	a.did(t, "Hafsa", "blocked", "Ali") // only the block, without ending the connection
	a.expectClosed(t, ali, "Hafsa")
	a.expectConnections(t, ali)
}

// M5-09, AC-3
func TestAHiddenCandidateStillAcceptsInvitations(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal, hafsa := a.candidate(t, "Bilal", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, bilal, "Hafsa").ID
	a.setVisibility(t, hafsa, "hidden")
	a.expectList(t, sentURL, bilal, "unavailable")
	a.expectClosed(t, bilal, "Hafsa")
	a.expectList(t, receivedURL, hafsa, "Bilal pending")

	a.answerWell(t, hafsa, id, "accept")
	a.expectConnections(t, bilal, "Hafsa")
	a.expectConnections(t, hafsa, "Bilal")
	a.expectSurname(t, bilal, "Hafsa", true)
	a.expectList(t, sentURL, bilal)
}

// M5-09, AC-4 and AC-5
func TestAnInvitationFromAHiddenCandidateIsNotShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	usman, hafsa := a.candidate(t, "Usman", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, hafsa, "Usman").ID
	a.setVisibility(t, hafsa, "hidden")
	a.expectList(t, receivedURL, usman)
	expect(t, a.answer(usman, id, "accept"), http.StatusNotFound, notAvailable)
	a.expectList(t, sentURL, hafsa, "Usman pending") // it is still hers

	a.setVisibility(t, hafsa, "discoverable")
	a.expectList(t, receivedURL, usman, "Hafsa pending")
	a.answerWell(t, usman, id, "accept")
}

// M5-09, AC-6
func TestAHiddenCandidateSearchesButDoesNotInvite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.expectFound(t, recommendationsURL, hafsa, "Ali")
	a.setVisibility(t, hafsa, "hidden")

	a.expectFound(t, searchURL, hafsa, "Ali")
	a.expectCanInvite(t, hafsa, "Ali", false)
	expect(t, a.inviteID(hafsa, a.id(t, "Ali")), http.StatusConflict, notLive)
	res := a.send("GET", recommendationsURL, hafsa, "")
	var list struct {
		Data           []any
		ProfileNotLive bool
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != 0 || !list.ProfileNotLive {
		t.Errorf("expected no recommendations, got %d %s", res.Code, res.Body)
	}
}
