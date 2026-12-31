package invitations

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	searchURL          = "/api/v1/search"
	recommendationsURL = "/api/v1/recommendations"
	closeMatchesURL    = "/api/v1/close-matches"
	shortlistURL       = "/api/v1/shortlist"
	notInterestedURL   = "/api/v1/not-interested"
)

// expectFound checks who is in the search or in another list of people, in alphabetical order.
func (a *app) expectFound(t *testing.T, url, token string, want ...string) {
	t.Helper()
	method, body := "GET", ""
	if url == searchURL {
		method, body = "POST", `{}`
	}
	res := a.send(method, url, token, body)
	var list struct{ Data []struct{ FirstName string } }
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK {
		t.Fatalf("%s: expected 200 and a list, got %d %s", url, res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		got = append(got, one.FirstName)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s: expected %q, got %q", url, want, got)
	}
}

// choose adds someone to the shortlist, or marks them as not interested.
func (a *app) choose(t *testing.T, token, name, list string) {
	t.Helper()
	expect(t, a.send("PUT", "/api/v1/candidates/"+a.id(t, name)+"/"+list, token, ""), http.StatusNoContent, "")
}

// reject lets one person invite another, who rejects it. It returns the ID of the invitation.
func (a *app) reject(t *testing.T, sender, recipient, recipientName string) string {
	t.Helper()
	id := a.invite(t, sender, recipientName).ID
	a.answerWell(t, recipient, id, "reject")
	return id
}

// M5-05, AC-1 and AC-5 (AC-INV-001)
func TestARejectedPersonNoLongerFindsWhoRejectedThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	tokens := map[string]string{}
	for _, name := range []string{"Hafsa", "Laiba", "Sara", "Shanza"} {
		tokens[name] = a.candidate(t, name, "female")
		a.choose(t, ali, name, "shortlist")
	}
	// Sara fits him, and the others miss one Mandatory preference, so they are close matches.
	a.change(t, "Sara", "smoking = 'never'")
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, 'smoking', 'mandatory', '{never}' FROM candidates WHERE first_name = 'Ali'`)
	a.expectFound(t, recommendationsURL, ali, "Sara")
	a.expectFound(t, closeMatchesURL, ali, "Hafsa", "Laiba", "Shanza")

	a.answerWell(t, tokens["Hafsa"], a.invite(t, ali, "Hafsa").ID, "accept")
	a.answerWell(t, tokens["Laiba"], a.invite(t, ali, "Laiba").ID, "accept")
	a.reject(t, ali, tokens["Shanza"], "Shanza")
	a.reject(t, ali, tokens["Sara"], "Sara")

	a.expectConnections(t, ali, "Laiba", "Hafsa")
	a.expectFound(t, searchURL, ali, "Hafsa", "Laiba")
	a.expectFound(t, shortlistURL, ali, "Hafsa", "Laiba")
	a.expectFound(t, recommendationsURL, ali)
	a.expectFound(t, closeMatchesURL, ali)
	a.expectFound(t, searchURL, tokens["Shanza"], "Ali") // it works one way
}

// M5-05, AC-2, AC-3 and AC-4 (AC-INV-002)
func TestARejectionLooksExactlyLikeAHiddenProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, shanza := a.candidate(t, "Ali", "male"), a.candidate(t, "Shanza", "female")
	a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	hidden, rejected := a.invite(t, farhan, "Hafsa").ID, a.invite(t, farhan, "Shanza").ID
	a.answerWell(t, shanza, rejected, "reject")
	a.change(t, "Hafsa", "profile_visibility = 'hidden'")

	for _, person := range []struct{ id, invitation string }{
		{a.id(t, "Hafsa"), hidden}, {a.id(t, "Shanza"), rejected},
	} {
		expect(t, a.send("GET", "/api/v1/candidates/"+person.id, ali, ""), http.StatusNotFound, notAvailable)
		expect(t, a.inviteID(ali, person.id), http.StatusNotFound, notAvailable)
		expect(t, a.answer(ali, person.invitation, "withdraw"), http.StatusNotFound, notAvailable)
	}

	a.expectList(t, sentURL, ali, "unavailable by Farhan Ahmed, brother", "unavailable by Farhan Ahmed, brother")
	var list struct{ Data []map[string]any }
	body := a.send("GET", sentURL, ali, "").Body.String()
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, one := range list.Data {
		delete(one, "id")
		delete(one, "sentAt")
		text, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, string(text))
	}
	if entries[0] != entries[1] || strings.Contains(body, "reject") || strings.Contains(body, a.id(t, "Shanza")) {
		t.Errorf("nothing may tell the two apart, got %s", body)
	}

	// When she also hides her profile, and shows it again, nothing changes for him.
	for _, visibility := range []string{"hidden", "discoverable"} {
		a.change(t, "Shanza", "profile_visibility = '"+visibility+"'")
		a.expectList(t, sentURL, ali, "unavailable by Farhan Ahmed, brother", "unavailable by Farhan Ahmed, brother")
	}
}

// M5-05, AC-6 and AC-7 (AC-INV-003)
func TestWhoRejectedSomeoneCanInviteThemLater(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, shanza := a.candidate(t, "Ali", "male"), a.candidate(t, "Shanza", "female")
	mother := a.represent(t, "Nadia", "Shanza", "full_manager", "send_invitations")
	a.reject(t, ali, shanza, "Shanza")
	a.expectList(t, sentURL, ali, "unavailable")
	a.expectCanInvite(t, shanza, "Ali", true)

	id := a.invite(t, mother, "Ali").ID
	a.sent.Expect(t, "shanza@example.com"+newInvitation, "ali@example.com"+newInvitation)
	a.expectList(t, receivedURL, ali, "Shanza pending by Nadia, brother")
	a.expectCanInvite(t, ali, "Shanza", false) // he can open her profile, and has to answer
	a.expectList(t, sentURL, ali)

	a.answerWell(t, shanza, id, "withdraw")
	a.expectFound(t, searchURL, ali, "Shanza")
	a.expectList(t, sentURL, ali)
	a.change(t, "Shanza", "profile_visibility = 'hidden'")
	a.expectList(t, sentURL, ali) // the old rejection doesn't come back
	a.change(t, "Shanza", "profile_visibility = 'discoverable'")

	// A second rejection counts again, and only that invitation is in his list.
	a.reject(t, ali, shanza, "Shanza")
	a.expectFound(t, searchURL, ali)
	a.expectList(t, sentURL, ali, "unavailable")
	if got := a.query(t, `SELECT string_agg(coalesce(email, 'counts'), ' ' ORDER BY events.created_at)
		FROM relationship_events AS events LEFT JOIN accounts ON accounts.id = undone_account_id`); got != "nadia@example.com counts" {
		t.Errorf("expected both rejections, and who undid the first, got %q", got)
	}
}

// M5-05, AC-6 and AC-8
func TestAnInvitationUndoesWhatItsSenderDidBefore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Bilal", "male")
	for _, kind := range []string{"connection_ended", "hidden_from", "not_interested"} {
		a.did(t, "Hafsa", kind, "Ali")
		a.did(t, "Hafsa", kind, "Bilal")
	}
	a.expectFound(t, searchURL, ali)
	a.invite(t, hafsa, "Ali")
	a.expectFound(t, searchURL, ali, "Hafsa")
	a.expectFound(t, searchURL, hafsa, "Ali") // and nothing changes for Bilal
	a.expectFound(t, notInterestedURL, hafsa, "Bilal")
	entries, _ := a.history(t, hafsa, "1")
	var got []string
	for _, one := range entries {
		got = append(got, one.text())
	}
	slices.Sort(got) // two of them happened at the same moment
	if want := []string{
		"connection_ended Ali by Hafsa Khan", "connection_ended Bilal by Hafsa Khan",
		"hidden_from Ali by Hafsa Khan", "hidden_from Bilal by Hafsa Khan",
		"invitation_sent Ali by Hafsa Khan", "shown_to Ali by Hafsa Khan",
	}; !slices.Equal(got, want) {
		t.Errorf("expected %q, got %q", want, got)
	}
}

// M5-05: a refused invitation changes nothing, and a block is only undone by hand.
func TestARefusedInvitationUndoesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.reject(t, ali, hafsa, "Hafsa")
	a.setLimit(t, "1")
	a.candidate(t, "Bilal", "male")
	a.invite(t, hafsa, "Bilal")
	expect(t, a.inviteID(hafsa, a.id(t, "Ali")), http.StatusTooManyRequests, noneLeft)
	a.expectFound(t, searchURL, ali)

	a.setLimit(t, "30")
	a.did(t, "Hafsa", "blocked", "Ali")
	expect(t, a.inviteID(hafsa, a.id(t, "Ali")), http.StatusNotFound, notAvailable)
	a.undid(t, "Hafsa", "blocked", "hafsa@example.com")
	a.expectFound(t, searchURL, ali) // she still rejected him
}

// M5-05, AC-8
func TestAcceptingUndoesNotInterested(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, ali, "Hafsa").ID
	a.choose(t, hafsa, "Ali", "not-interested")
	a.choose(t, ali, "Hafsa", "not-interested") // his own choice after inviting her stays
	a.expectFound(t, notInterestedURL, hafsa, "Ali")
	a.answerWell(t, hafsa, id, "accept")
	a.expectFound(t, notInterestedURL, hafsa)
	a.expectFound(t, searchURL, hafsa, "Ali")
	a.expectFound(t, notInterestedURL, ali, "Hafsa")
}
