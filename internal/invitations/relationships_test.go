package invitations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	onlyCandidateChanges = refusal("403", "Only the candidate can change this.")
	noConnection         = refusal("404", "Connection not found.")
)

// connect lets one person invite another, who accepts. It returns the ID of the connection.
func (a *app) connect(t *testing.T, sender, recipient, recipientName string) string {
	t.Helper()
	id := a.invite(t, sender, recipientName).ID
	a.answerWell(t, recipient, id, "accept")
	return a.query(t, "SELECT id::text FROM connections WHERE invitation_id = $1", id)
}

func (a *app) end(token, id string) *httptest.ResponseRecorder {
	return a.send("POST", connectionsURL+"/"+id+"/end", token, "")
}

// expectSurname opens a profile and checks if it shows the surname.
func (a *app) expectSurname(t *testing.T, token, name string, want bool) {
	t.Helper()
	res := a.send("GET", "/api/v1/candidates/"+a.id(t, name), token, "")
	var profile struct{ Basics struct{ LastName *string } }
	if err := json.Unmarshal(res.Body.Bytes(), &profile); err != nil || res.Code != http.StatusOK || (profile.Basics.LastName != nil) != want {
		t.Errorf("%s: expected a surname: %v, got %d %s", name, want, res.Code, res.Body)
	}
}

// M5-08, AC-1 and AC-2 (AC-INV-006, first part)
func TestACandidateEndsAConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.exec(t, "UPDATE candidates SET first_name_only = true")
	id := a.connect(t, ali, hafsa, "Hafsa")
	a.sent.Expect(t, "hafsa@example.com"+newInvitation, "ali@example.com"+invitationAccepted)
	a.expectSurname(t, hafsa, "Ali", true)

	a.change(t, "Hafsa", "verification_status = 'pending'") // she may always leave
	expect(t, a.end(hafsa, id), http.StatusNoContent, "")
	a.change(t, "Hafsa", "verification_status = 'verified'")

	a.sent.Expect(t) // he is not told
	a.expectConnections(t, ali)
	a.expectConnections(t, hafsa)
	a.expectFound(t, searchURL, ali)
	a.expectFound(t, searchURL, hafsa, "Ali")
	expect(t, a.send("GET", "/api/v1/candidates/"+a.id(t, "Hafsa"), ali, ""), http.StatusNotFound, notAvailable)
	a.expectSurname(t, hafsa, "Ali", false)
	a.expectHistory(t, hafsa, "connection_ended Ali by Hafsa Khan", "invitation_accepted Ali by Hafsa Khan", "invitation_received Ali")
	a.expectHistory(t, ali, "invitation_accepted", "invitation_sent by Ali Khan")

	// Ending it again, by either of them, changes nothing.
	expect(t, a.end(hafsa, id), http.StatusNoContent, "")
	expect(t, a.end(ali, id), http.StatusNoContent, "")
	a.expectFound(t, searchURL, hafsa, "Ali")
	if got := a.query(t, "SELECT count(*)::text FROM relationship_events"); got != "1" {
		t.Errorf("expected one event, got %s", got)
	}
}

// M5-08, AC-3
func TestWhoEndedAConnectionCanInviteAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	old := a.connect(t, ali, hafsa, "Hafsa")
	expect(t, a.end(hafsa, old), http.StatusNoContent, "")
	expect(t, a.inviteID(ali, a.id(t, "Hafsa")), http.StatusNotFound, notAvailable)

	id := a.invite(t, hafsa, "Ali").ID
	a.expectFound(t, searchURL, ali, "Hafsa")
	a.expectConnections(t, ali) // the old connection doesn't come back
	a.answerWell(t, ali, id, "accept")
	a.expectConnections(t, hafsa, "Ali")
	expect(t, a.end(hafsa, old), http.StatusNoContent, "") // the old one is not the new one
	a.expectConnections(t, hafsa, "Ali")
}

// M5-08
func TestOnlyTheTwoCandidatesEndTheirConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	id := a.connect(t, ali, hafsa, "Hafsa")
	expect(t, a.end("", id), http.StatusUnauthorized, logInAgain)
	expect(t, a.end(farhan, id), http.StatusForbidden, onlyCandidateChanges)
	expect(t, a.end(a.signUp(t, "New", "candidate"), id), http.StatusConflict, noProfile)
	expect(t, a.end(sara, id), http.StatusNotFound, noConnection)
	for _, wrong := range []string{nobody, "not-an-id"} {
		expect(t, a.end(ali, wrong), http.StatusNotFound, noConnection)
	}
	a.expectConnections(t, ali, "Hafsa")
}

// exclude blocks someone or hides from them (PUT), or undoes that (DELETE). what is "block" or "hide".
func (a *app) exclude(method, token, id, what string) *httptest.ResponseRecorder {
	return a.send(method, "/api/v1/candidates/"+id+"/"+what, token, "")
}

// excludeWell expects that to work.
func (a *app) excludeWell(t *testing.T, method, token, name, what string) {
	t.Helper()
	expect(t, a.exclude(method, token, a.id(t, name), what), http.StatusNoContent, "")
}

// M5-08, AC-4 (AC-PRV-004) and AC-7
func TestBlockingWorksBothWays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal, sara := a.candidate(t, "Bilal", "male"), a.candidate(t, "Sara", "female")
	a.change(t, "Sara", "verification_status = 'expired'") // it works without verification
	for range 2 {                                          // the second time changes nothing
		a.excludeWell(t, "PUT", sara, "Bilal", "block")
	}
	a.change(t, "Sara", "verification_status = 'verified'")

	a.sent.Expect(t) // he is not told
	for _, one := range []struct{ token, other string }{{sara, "Bilal"}, {bilal, "Sara"}} {
		id := a.id(t, one.other)
		a.expectFound(t, searchURL, one.token)
		expect(t, a.send("GET", "/api/v1/candidates/"+id, one.token, ""), http.StatusNotFound, notAvailable)
		expect(t, a.inviteID(one.token, id), http.StatusNotFound, notAvailable)
	}

	a.excludeWell(t, "DELETE", bilal, "Sara", "block") // it is not his to undo
	a.expectFound(t, searchURL, bilal)
	for range 2 {
		a.excludeWell(t, "DELETE", sara, "Bilal", "block")
	}
	a.expectFound(t, searchURL, bilal, "Sara")
	a.expectFound(t, searchURL, sara, "Bilal")
	a.expectHistory(t, sara, "unblocked Bilal by Sara Khan", "blocked Bilal by Sara Khan")
	a.expectHistory(t, bilal)
	a.excludeWell(t, "PUT", sara, "Bilal", "block") // and she can do it again
	a.expectFound(t, searchURL, bilal)
}

// M5-08, AC-5 and AC-7
func TestBlockingEndsTheConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.connect(t, ali, hafsa, "Hafsa")
	a.excludeWell(t, "PUT", hafsa, "Ali", "block")
	a.expectConnections(t, ali)
	a.expectConnections(t, hafsa)

	a.excludeWell(t, "DELETE", hafsa, "Ali", "block")
	a.expectConnections(t, hafsa)
	a.expectFound(t, searchURL, hafsa, "Ali")
	a.expectFound(t, searchURL, ali) // she still ended it
}

// M5-08, AC-6 and AC-7
func TestBlockingOrHidingAnswersThePendingInvitation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	status := func(id string) string {
		return a.query(t, `SELECT status || ' ' || new_status || ' ' || email FROM invitations
			JOIN invitation_events AS events ON events.invitation_id = invitations.id AND events.old_status = 'pending'
			JOIN accounts ON accounts.id = events.account_id WHERE invitations.id = $1`, id)
	}
	for _, what := range []string{"block", "hide"} {
		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
		his := a.invite(t, ali, "Hafsa").ID
		a.excludeWell(t, "PUT", hafsa, "Ali", what)
		if got := status(his); got != "rejected rejected hafsa@example.com" {
			t.Errorf("%s: expected that she rejected his invitation, got %q", what, got)
		}
		a.expectList(t, sentURL, ali, "unavailable") // as for a hidden profile
		a.expectList(t, receivedURL, hafsa)
		a.excludeWell(t, "DELETE", hafsa, "Ali", what)
		a.expectFound(t, searchURL, ali) // the rejection stays
		a.expectList(t, sentURL, ali, "unavailable")

		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
		hers := a.invite(t, hafsa, "Ali").ID
		a.excludeWell(t, "PUT", hafsa, "Ali", what)
		if got := status(hers); got != "withdrawn withdrawn hafsa@example.com" {
			t.Errorf("%s: expected that she withdrew her invitation, got %q", what, got)
		}
		a.expectList(t, sentURL, hafsa)
		a.expectList(t, receivedURL, ali)
		a.excludeWell(t, "DELETE", hafsa, "Ali", what)
		a.expectFound(t, searchURL, ali, "Hafsa") // she never rejected him
	}
}

// M5-08, AC-8 and AC-9
func TestHidingWorksOneWay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	bilal := a.candidate(t, "Bilal", "male")
	for range 2 {
		a.excludeWell(t, "PUT", hafsa, "Ali", "hide")
	}
	a.expectFound(t, searchURL, ali)
	a.expectFound(t, searchURL, bilal, "Hafsa")
	a.expectFound(t, searchURL, hafsa, "Ali", "Bilal")
	for range 2 {
		a.excludeWell(t, "DELETE", hafsa, "Ali", "hide")
	}
	a.expectFound(t, searchURL, ali, "Hafsa")
	a.expectHistory(t, hafsa, "shown_to Ali by Hafsa Khan", "hidden_from Ali by Hafsa Khan")

	a.connect(t, ali, hafsa, "Hafsa")
	expect(t, a.exclude("PUT", hafsa, a.id(t, "Ali"), "hide"), http.StatusConflict,
		refusal("409", "You are connected. Please end the connection first."))
	a.expectConnections(t, ali, "Hafsa")
	a.expectFound(t, searchURL, ali, "Hafsa")
}

// M5-08, AC-10
func TestWhoCanNotBeOpenedCanStillBeBlockedAfterAnInvitation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	a.candidate(t, "Laiba", "female")
	expect(t, a.end(ali, a.connect(t, ali, hafsa, "Hafsa")), http.StatusNoContent, "")
	a.reject(t, sara, ali, "Ali")
	a.excludeWell(t, "PUT", ali, "Laiba", "hide") // she never had an invitation with him
	aliID := a.id(t, "Ali")
	for _, token := range []string{hafsa, sara} {
		expect(t, a.send("GET", "/api/v1/candidates/"+aliID, token, ""), http.StatusNotFound, notAvailable)
		a.excludeWell(t, "PUT", token, "Ali", "block")
	}
	a.expectFound(t, searchURL, ali, "Laiba")
	if got := a.query(t, "SELECT count(*)::text FROM relationship_events WHERE kind = 'blocked'"); got != "2" {
		t.Errorf("expected two blocks, got %s", got)
	}
}

// M5-08
func TestWhoMayBlockAndHide(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations", "shortlist", "browse")
	newcomer := a.signUp(t, "New", "candidate")
	a.excludeWell(t, "PUT", hafsa, "Ali", "hide")
	hafsaID := a.id(t, "Hafsa")
	for _, what := range []string{"block", "hide"} {
		for _, method := range []string{"PUT", "DELETE"} {
			expect(t, a.exclude(method, "", hafsaID, what), http.StatusUnauthorized, logInAgain)
			expect(t, a.exclude(method, farhan, hafsaID, what), http.StatusForbidden, onlyCandidateChanges)
			expect(t, a.exclude(method, newcomer, hafsaID, what), http.StatusConflict, noProfile)
		}
		// Someone who hid from him, himself, nobody, and no ID at all.
		for _, id := range []string{hafsaID, a.id(t, "Ali"), nobody, "not-an-id"} {
			expect(t, a.exclude("PUT", ali, id, what), http.StatusNotFound, notAvailable)
			expect(t, a.exclude("DELETE", ali, id, what), http.StatusNoContent, "")
		}
	}
	a.expectFound(t, searchURL, ali, "Sara")
}

// M5-08: a block and an accept, or an invitation, at the same moment wait for each other.
func TestABlockedPersonIsNeverConnected(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	aliID, hafsaID := a.id(t, "Ali"), a.id(t, "Hafsa")
	for range 10 { // the requests must overlap, so one try could miss a mistake
		id := a.invite(t, ali, "Hafsa").ID
		var group sync.WaitGroup
		var blocked, accepted *httptest.ResponseRecorder
		group.Go(func() { blocked = a.exclude("PUT", ali, hafsaID, "block") })
		group.Go(func() { accepted = a.answer(hafsa, id, "accept") })
		group.Go(func() { a.inviteID(hafsa, aliID) })
		group.Wait()
		expect(t, blocked, http.StatusNoContent, "")
		if accepted.Code != http.StatusOK && accepted.Code != http.StatusNotFound {
			t.Errorf("expected 200 or 404 for accepting, got %d %s", accepted.Code, accepted.Body)
		}
		if got := a.query(t, `SELECT (SELECT count(*) FROM connections WHERE ended_at IS NULL)
			|| ' ' || (SELECT count(*) FROM invitations WHERE status = 'pending')`); got != "0 0" {
			t.Fatalf("expected no open connection and nothing pending, got %q", got)
		}
		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
	}
}

const (
	blockedURL    = "/api/v1/blocked"
	hiddenFromURL = "/api/v1/hidden-from"
)

// expectExcluded checks one page of the people whom someone blocked or hides from, in this order.
func (a *app) expectExcluded(t *testing.T, url, token string, total int, want ...string) {
	t.Helper()
	res := a.send("GET", url, token, "")
	var list struct {
		Data []struct {
			ID, FirstName string
			At            time.Time
		}
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		got = append(got, one.FirstName)
		if one.ID != a.id(t, one.FirstName) || time.Since(one.At).Abs() > time.Minute {
			t.Errorf("expected the ID and the moment of %s, got %+v", one.FirstName, one)
		}
	}
	if !slices.Equal(got, want) || list.Meta.Total != total || list.Meta.PageSize != 20 {
		t.Errorf("%s: expected %q of %d, got %q and %+v", url, want, total, got, list.Meta)
	}
	if strings.Contains(res.Body.String(), "Khan") {
		t.Errorf("a surname must not be in the list, got %s", res.Body)
	}
}

// M5-08, AC-11
func TestACandidateReadsWhomTheyBlockedAndHideFrom(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	sara := a.candidate(t, "Sara", "female")
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	a.candidate(t, "Usman", "male")
	a.expectExcluded(t, blockedURL, sara, 0)
	a.excludeWell(t, "PUT", sara, "Ali", "block")
	a.excludeWell(t, "PUT", sara, "Bilal", "block")
	a.excludeWell(t, "PUT", sara, "Usman", "hide")

	a.change(t, "Sara", "verification_status = 'expired'") // it works without verification
	a.change(t, "Bilal", "profile_visibility = 'hidden'")  // and she can still undo this one
	a.expectExcluded(t, blockedURL, sara, 2, "Bilal", "Ali")
	a.expectExcluded(t, hiddenFromURL, sara, 1, "Usman")
	a.expectExcluded(t, blockedURL, ali, 0) // he can't see that he was blocked
	a.expectExcluded(t, blockedURL, bilal, 0)

	a.excludeWell(t, "DELETE", sara, "Bilal", "block")
	a.excludeWell(t, "DELETE", sara, "Usman", "hide")
	a.expectExcluded(t, blockedURL, sara, 1, "Ali")
	a.expectExcluded(t, hiddenFromURL, sara, 0)
	a.change(t, "Ali", "deleted_at = now()")
	a.expectExcluded(t, blockedURL, sara, 0)
}

// M5-08, AC-11
func TestOnlyTheCandidateReadsTheseLists(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations", "browse")
	newcomer := a.signUp(t, "New", "candidate")
	for _, url := range []string{blockedURL, hiddenFromURL} {
		expect(t, a.send("GET", url, "", ""), http.StatusUnauthorized, logInAgain)
		expect(t, a.send("GET", url, farhan, ""), http.StatusForbidden, onlyCandidateChanges)
		expect(t, a.send("GET", url, newcomer, ""), http.StatusConflict, noProfile)
		if res := a.send("GET", url+"?page=0", ali, ""); res.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400 for page 0, got %d", url, res.Code)
		}
	}
}

// M5-08, AC-11
func TestTheListOfBlockedPeopleHas20ToAPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 21)
	// One statement, so all at the same moment: only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT his.id, hers.id, 'blocked', his.account_id FROM candidates AS his, candidates AS hers
		WHERE his.first_name = 'Ali' AND hers.gender = 'female'`)
	seen := map[string]bool{}
	for page, size := range map[string]int{"1": 20, "2": 1, "3": 0} {
		var list struct{ Data []struct{ ID string } }
		res := a.send("GET", blockedURL+"?page="+page, ali, "")
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != size || !strings.Contains(res.Body.String(), `"total":21`) {
			t.Errorf("page %s: expected %d of 21, got %d %s", page, size, res.Code, res.Body)
		}
		for _, one := range list.Data {
			seen[one.ID] = true
		}
	}
	if len(seen) != 21 {
		t.Errorf("expected everyone on exactly one page, got %d", len(seen))
	}
}
