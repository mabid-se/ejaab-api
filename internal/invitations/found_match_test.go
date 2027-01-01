package invitations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	foundMatchURL = "/api/v1/profile/found-match"
	privacyURL    = "/api/v1/profile/privacy"
	saysNothing   = `{"metOnEjaab":null,"storyConsent":false}`
)

func (a *app) foundMatch(token, body string) *httptest.ResponseRecorder {
	return a.send("PUT", foundMatchURL, token, body)
}

// foundMatchWell marks "Found my match" and expects that to work.
func (a *app) foundMatchWell(t *testing.T, token, body string) {
	t.Helper()
	expect(t, a.foundMatch(token, body), http.StatusNoContent, "")
}

// expectFoundMatch checks what the own privacy settings say about it, written as JSON with
// its keys in alphabetical order.
func (a *app) expectFoundMatch(t *testing.T, token, visibility, want string) {
	t.Helper()
	res := a.send("GET", privacyURL, token, "")
	var privacy struct {
		ProfileVisibility string
		FoundMatch        json.RawMessage
	}
	if err := json.Unmarshal(res.Body.Bytes(), &privacy); err != nil || res.Code != http.StatusOK ||
		privacy.ProfileVisibility != visibility || string(privacy.FoundMatch) != want {
		t.Errorf("expected %s and %s, got %d %s", visibility, want, res.Code, res.Body)
	}
}

// expectSaved checks the saved rows of everyone who found a match, the oldest first, as
// "met, consent given, consent ended, came back".
func (a *app) expectSaved(t *testing.T, want string) {
	t.Helper()
	got := a.query(t, `SELECT coalesce(string_agg(concat_ws(' ', coalesce(met_on_ejaab::text, 'null'), (consented_at IS NOT NULL)::text,
		(consent_ended_at IS NOT NULL)::text, (came_back_at IS NOT NULL)::text), ', ' ORDER BY created_at), '') FROM found_matches`)
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

// M5-10, AC-1 (AC-INV-008), AC-2, AC-3, AC-5 and AC-9
func TestFindingAMatchClosesAllPendingInvitations(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal, usman, ali := a.candidate(t, "Bilal", "male"), a.candidate(t, "Usman", "male"), a.candidate(t, "Ali", "male")
	laiba, sara := a.candidate(t, "Laiba", "female"), a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Bilal", "full_manager", "send_invitations")
	a.represent(t, "Nadia", "Laiba", "wali", "read_conversations")
	a.expectFoundMatch(t, laiba, "discoverable", "null")
	other := a.invite(t, bilal, "Sara").ID
	toLaiba := a.invite(t, farhan, "Laiba").ID
	toUsman := a.invite(t, laiba, "Usman").ID
	a.sent.Expect(t, "sara@example.com"+newInvitation, "laiba@example.com"+newInvitation, "usman@example.com"+newInvitation)

	a.foundMatchWell(t, laiba, saysNothing)
	a.expectFoundMatch(t, laiba, "found_match", saysNothing)
	a.sent.Expect(t) // nobody is told on their phone

	a.expectList(t, sentURL, bilal, "closed by Farhan Ahmed, brother", "Sara pending")
	a.expectList(t, sentURL, farhan, "closed by Farhan Ahmed, brother", "Sara pending")
	a.expectList(t, receivedURL, usman, "closed")
	a.expectList(t, sentURL, laiba)
	a.expectList(t, receivedURL, laiba)
	a.expectList(t, receivedURL, sara, "Bilal pending") // not hers
	for _, body := range []string{
		a.send("GET", sentURL, bilal, "").Body.String(), a.send("GET", receivedURL, usman, "").Body.String(),
	} {
		if strings.Contains(body, "Laiba") || strings.Contains(body, a.id(t, "Laiba")) || strings.Contains(body, "wali") {
			t.Errorf("a closed invitation must not say who it was, got %s", body)
		}
	}
	if body := a.send("GET", receivedURL, usman, "").Body.String(); !strings.Contains(body, `"chatReaders":[]`) || !strings.Contains(body, `"candidate":null`) {
		t.Errorf("expected no card and an empty list of readers, got %s", body)
	}

	// Nobody new finds her, and the old link says nothing more.
	a.expectFound(t, searchURL, ali, "Sara")
	a.expectFound(t, recommendationsURL, ali, "Sara")
	a.expectClosed(t, bilal, "Laiba")
	expect(t, a.inviteID(bilal, a.id(t, "Laiba")), http.StatusNotFound, notAvailable)

	// Nothing can be done with a closed invitation.
	expect(t, a.answer(bilal, toLaiba, "withdraw"), http.StatusNotFound, notAvailable)
	expect(t, a.answer(usman, toUsman, "accept"), http.StatusNotFound, notAvailable)
	expect(t, a.answer(laiba, toLaiba, "accept"), http.StatusConflict, tooLate)
	a.answerWell(t, sara, other, "accept")

	a.expectHistory(t, usman, "invitation_received")
	entries, _ := a.history(t, laiba, "1")
	for _, one := range entries[:2] {
		if one.Action != "invitation_closed" || one.By == nil || one.By.Name != "Laiba Khan" {
			t.Errorf("expected that she closed both invitations, got %+v", one)
		}
	}
}

// M5-10: only what was pending is closed.
func TestFindingAMatchDoesNotChangeOlderAnswers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal, usman := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Usman", "male")
	laiba := a.candidate(t, "Laiba", "female")
	a.exec(t, "UPDATE candidates SET first_name_only = true")
	a.connect(t, ali, laiba, "Laiba")
	a.reject(t, bilal, laiba, "Laiba")
	a.answerWell(t, usman, a.invite(t, usman, "Laiba").ID, "withdraw")
	a.foundMatchWell(t, laiba, saysNothing)

	// AC-4
	a.expectConnections(t, ali, "Laiba")
	a.expectConnections(t, laiba, "Ali")
	a.expectSurname(t, ali, "Laiba", true)

	a.expectList(t, sentURL, bilal, "unavailable") // he can't learn that he was rejected
	a.expectList(t, sentURL, usman)
}

// M5-10, AC-6
func TestTheConsentIsSavedAndCanBeTakenBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	laiba := a.candidate(t, "Laiba", "female")
	const agrees, metOnly = `{"metOnEjaab":true,"storyConsent":true}`, `{"metOnEjaab":true,"storyConsent":false}`

	a.foundMatchWell(t, laiba, agrees)
	a.expectFoundMatch(t, laiba, "found_match", agrees)
	a.expectSaved(t, "true true false false")
	given := a.query(t, "SELECT consented_at::text FROM found_matches")
	a.foundMatchWell(t, laiba, agrees)
	if again := a.query(t, "SELECT consented_at::text FROM found_matches"); again != given {
		t.Errorf("sending it again must keep the time %s, got %s", given, again)
	}

	a.foundMatchWell(t, laiba, metOnly)
	a.expectFoundMatch(t, laiba, "found_match", metOnly)
	a.expectSaved(t, "true true true false")
	ended := a.query(t, "SELECT consent_ended_at::text FROM found_matches")
	a.foundMatchWell(t, laiba, `{"metOnEjaab":false,"storyConsent":false}`)
	a.expectFoundMatch(t, laiba, "found_match", `{"metOnEjaab":false,"storyConsent":false}`)
	if again := a.query(t, "SELECT consent_ended_at::text FROM found_matches"); again != ended {
		t.Errorf("the consent ended at %s, got %s", ended, again)
	}

	a.foundMatchWell(t, laiba, agrees)
	a.expectFoundMatch(t, laiba, "found_match", agrees)
	a.expectSaved(t, "true true false false") // still one match
	if again := a.query(t, "SELECT consented_at::text FROM found_matches"); again == given {
		t.Error("a new consent needs its own time")
	}
}

// M5-10, AC-7
func TestConsentNeedsAMatchOnEjaab(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, laiba := a.candidate(t, "Ali", "male"), a.candidate(t, "Laiba", "female")
	a.invite(t, ali, "Laiba")
	wrong := func(message string) string {
		return `{"errors":[{"field":"storyConsent","message":"` + message + `"}],"message":"Please check the details you entered.","statusCode":400}`
	}
	for body, message := range map[string]string{
		`{"metOnEjaab":false,"storyConsent":true}`: "This is only possible if you met on Ejaab.",
		`{"metOnEjaab":null,"storyConsent":true}`:  "This is only possible if you met on Ejaab.",
		`{"storyConsent":true}`:                    "This is only possible if you met on Ejaab.",
		`{"metOnEjaab":true,"storyConsent":null}`:  "Please choose one of the options.",
		`{}`: "Please choose one of the options.",
	} {
		expect(t, a.foundMatch(laiba, body), http.StatusBadRequest, wrong(message))
	}
	a.expectFoundMatch(t, laiba, "discoverable", "null") // nothing is saved
	a.expectList(t, receivedURL, laiba, "Ali pending")
}

// M5-10, AC-8
func TestACandidateComesBackAfterAMatch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	bilal, laiba := a.candidate(t, "Bilal", "male"), a.candidate(t, "Laiba", "female")
	for range 2 { // two closed invitations in 30 days don't count
		a.invite(t, bilal, "Laiba")
		a.foundMatchWell(t, laiba, `{"metOnEjaab":true,"storyConsent":true}`)
		a.setVisibility(t, laiba, "discoverable")
		a.expectFoundMatch(t, laiba, "discoverable", "null")
	}
	a.expectSaved(t, "true true true true, true true true true")
	a.expectFound(t, searchURL, bilal, "Laiba")
	a.expectList(t, sentURL, bilal, "closed", "closed")
	a.expectList(t, receivedURL, laiba)

	id := a.invite(t, bilal, "Laiba").ID
	a.expectList(t, sentURL, bilal, "Laiba pending", "closed", "closed")
	a.answerWell(t, bilal, id, "withdraw")
	a.expectCanInvite(t, laiba, "Bilal", true)
	a.invite(t, laiba, "Bilal")
	a.expectList(t, receivedURL, bilal, "Laiba pending")

	// She can also come back while she stays hidden (M5-09).
	a.foundMatchWell(t, laiba, saysNothing)
	a.setVisibility(t, laiba, "hidden")
	a.expectFoundMatch(t, laiba, "hidden", "null")
	a.expectSaved(t, "true true true true, true true true true, null false false true")
}

// M5-10
func TestOnlyTheCandidateFindsAMatch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	laiba := a.candidate(t, "Laiba", "female")
	farhan := a.represent(t, "Farhan", "Laiba", "full_manager", "send_invitations", "edit_profile")
	expect(t, a.foundMatch(farhan, saysNothing), http.StatusForbidden, onlyCandidateChanges)
	a.expectFoundMatch(t, laiba, "discoverable", "null")
	expect(t, a.foundMatch("", saysNothing), http.StatusUnauthorized, logInAgain)
	expect(t, a.foundMatch(a.signUp(t, "New", "candidate"), saysNothing), http.StatusConflict, noProfile)
}

// M5-10: an invitation or an answer at the same moment waits, so nothing stays pending.
func TestNothingIsPendingAfterAMatchIsFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal, laiba := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Laiba", "female")
	a.candidate(t, "Usman", "male")
	laibaID, usmanID := a.id(t, "Laiba"), a.id(t, "Usman")
	for range 10 { // the requests must overlap, so one try could miss a mistake
		old := a.invite(t, ali, "Laiba").ID
		var group sync.WaitGroup
		var found, accepted *httptest.ResponseRecorder
		group.Go(func() { a.inviteID(bilal, laibaID) })
		group.Go(func() { a.inviteID(laiba, usmanID) })
		group.Go(func() { accepted = a.answer(laiba, old, "accept") })
		group.Go(func() { found = a.foundMatch(laiba, saysNothing) })
		group.Wait()
		expect(t, found, http.StatusNoContent, "")
		if accepted.Code != http.StatusOK && accepted.Code != http.StatusConflict {
			t.Errorf("expected 200 or 409 for accepting, got %d %s", accepted.Code, accepted.Body)
		}
		if got := a.query(t, "SELECT count(*)::text FROM invitations WHERE status = 'pending'"); got != "0" {
			t.Fatalf("expected nothing pending, got %s", got)
		}
		a.setVisibility(t, laiba, "discoverable")
		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
	}
}
