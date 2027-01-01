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

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	connectionsURL = "/api/v1/connections"

	invitationAccepted = ": An invitation was accepted."
)

var (
	onlyCandidate    = refusal("403", "Only the candidate can answer an invitation.")
	noInvitation     = refusal("404", "Invitation not found.")
	alreadyConnected = refusal("409", "You are already connected with this person.")
	tooLate          = refusal("409", "This invitation can no longer be changed.")
	twiceAlready     = refusal("409", "You can invite the same person twice in 30 days. Please try again later.")
)

// answer accepts, rejects or withdraws an invitation.
func (a *app) answer(token, id, action string) *httptest.ResponseRecorder {
	return a.send("POST", sendURL+"/"+id+"/"+action, token, "")
}

// answerWell expects that to work.
func (a *app) answerWell(t *testing.T, token, id, action string) {
	t.Helper()
	want := http.StatusNoContent
	if action == "accept" {
		want = http.StatusOK
	}
	if res := a.answer(token, id, action); res.Code != want {
		t.Fatalf("%s: expected %d, got %d %s", action, want, res.Code, res.Body)
	}
}

type connection struct {
	ID        string
	Candidate struct {
		ID, FirstName, Relation string
		LastName                *string
	}
	ConnectedAt time.Time
}

// expectConnections checks with whom someone is connected, the newest first.
func (a *app) expectConnections(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", connectionsURL, token, "")
	var list struct {
		Data []connection
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		got = append(got, one.Candidate.FirstName)
		if age := time.Since(one.ConnectedAt); one.ID == "" || one.Candidate.Relation != "connected" || age < -time.Minute || age > time.Minute {
			t.Errorf("expected an ID, the relation and the moment of accepting, got %+v", one)
		}
	}
	if !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("expected connections with %q, got %q and %+v", want, got, list.Meta)
	}
}

// M5-04, AC-1
func TestAcceptingConnectsBothPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	a.change(t, "Ali", "first_name_only = true")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	a.expectConnections(t, ali)
	byAli, byFarhan := a.invite(t, ali, "Hafsa"), a.invite(t, farhan, "Sara")
	a.sent.Expect(t, "hafsa@example.com"+newInvitation, "sara@example.com"+newInvitation)

	res := a.answer(hafsa, byAli.ID, "accept")
	var made connection
	if err := json.Unmarshal(res.Body.Bytes(), &made); err != nil || res.Code != http.StatusOK || made.ID == "" ||
		made.Candidate.ID != a.id(t, "Ali") || made.Candidate.Relation != "connected" ||
		made.Candidate.LastName == nil || *made.Candidate.LastName != "Khan" || time.Since(made.ConnectedAt).Abs() > time.Minute {
		t.Errorf("expected the connection with Ali and his surname, got %d %s", res.Code, res.Body)
	}
	a.sent.Expect(t, "ali@example.com"+invitationAccepted) // Farhan didn't send this one
	a.answerWell(t, sara, byFarhan.ID, "accept")
	a.sent.Expect(t, "ali@example.com"+invitationAccepted, "farhan@example.com"+invitationAccepted)

	a.expectConnections(t, ali, "Sara", "Hafsa")
	a.expectConnections(t, farhan, "Sara", "Hafsa")
	a.expectConnections(t, hafsa, "Ali")
	a.expectList(t, sentURL, ali)
	a.expectList(t, receivedURL, hafsa)
	a.expectHistory(t, hafsa, "invitation_accepted Ali by Hafsa Khan", "invitation_received Ali")
	a.expectHistory(t, ali, "invitation_accepted Sara", "invitation_accepted Hafsa",
		"invitation_sent Sara by Farhan Ahmed (representative)", "invitation_sent Hafsa by Ali Khan")
}

// M5-04, AC-1
func TestAFormerRepresentativeIsNotToldThatAnInvitationWasAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	id := a.invite(t, farhan, "Hafsa").ID
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	a.answerWell(t, hafsa, id, "accept")
	a.sent.Expect(t, "hafsa@example.com"+newInvitation, "ali@example.com"+invitationAccepted)
}

// M5-04, AC-2 and AC-10
func TestOnlyTheCandidateWhoReceivedAnInvitationAnswersIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations", "send_messages", "read_conversations")
	usman := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	id := a.invite(t, hafsa, "Ali").ID
	for _, action := range []string{"accept", "reject"} {
		expect(t, a.answer("", id, action), http.StatusUnauthorized, logInAgain)
		expect(t, a.answer(farhan, id, action), http.StatusForbidden, onlyCandidate)
		expect(t, a.answer(usman, id, action), http.StatusForbidden, onlyCandidate)
		expect(t, a.answer(a.signUp(t, "New"+action, "candidate"), id, action), http.StatusConflict, noProfile)
		for _, token := range []string{hafsa, sara} { // who sent it, and someone else
			expect(t, a.answer(token, id, action), http.StatusNotFound, noInvitation)
		}
		for _, wrong := range []string{nobody, "not-an-id"} {
			expect(t, a.answer(ali, wrong, action), http.StatusNotFound, noInvitation)
		}
		a.change(t, "Ali", "verification_status = 'pending'")
		expect(t, a.answer(ali, id, action), http.StatusForbidden, verifyFirst)
		a.change(t, "Ali", "verification_status = 'verified'")
	}
	a.expectConnections(t, ali)
	a.expectList(t, receivedURL, ali, "Hafsa pending")
}

// M5-04, AC-4
func TestARejectedInvitationLeavesTheListAndNobodyIsTold(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, ali, "Hafsa").ID
	res := a.answer(hafsa, id, "reject")
	expect(t, res, http.StatusNoContent, "")
	a.sent.Expect(t, "hafsa@example.com"+newInvitation)
	a.expectList(t, receivedURL, hafsa)
	a.expectConnections(t, hafsa)
	a.expectHistory(t, hafsa, "invitation_rejected Ali by Hafsa Khan", "invitation_received Ali")
	if entries, _ := a.history(t, ali, "1"); len(entries) != 1 {
		t.Errorf("his history must not show the rejection, got %+v", entries)
	}
}

// M5-04, AC-5
func TestTheSenderWithdrawsAnInvitation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	first, second := a.invite(t, ali, "Hafsa").ID, a.invite(t, farhan, "Sara").ID

	expect(t, a.answer("", first, "withdraw"), http.StatusUnauthorized, logInAgain)
	expect(t, a.answer(wali, first, "withdraw"), http.StatusForbidden, noPermission)
	for _, token := range []string{hafsa, sara} { // who received it, and someone else
		expect(t, a.answer(token, first, "withdraw"), http.StatusNotFound, noInvitation)
	}
	expect(t, a.answer(ali, "not-an-id", "withdraw"), http.StatusNotFound, noInvitation)
	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, a.answer(ali, first, "withdraw"), http.StatusForbidden, verifyFirst)
	a.change(t, "Ali", "verification_status = 'verified'")

	expect(t, a.answer(farhan, first, "withdraw"), http.StatusNoContent, "") // also one that Ali sent himself
	a.expectList(t, sentURL, ali, "Sara pending by Farhan Ahmed, brother")
	a.expectList(t, receivedURL, hafsa)
	expect(t, a.answer(ali, second, "withdraw"), http.StatusNoContent, "")
	a.expectList(t, sentURL, ali)
	a.expectList(t, receivedURL, sara)
	a.expectHistory(t, ali, "invitation_withdrawn Sara by Ali Khan", "invitation_withdrawn Hafsa by Farhan Ahmed (representative)",
		"invitation_sent Sara by Farhan Ahmed (representative)", "invitation_sent Hafsa by Ali Khan")
	a.expectHistory(t, hafsa, "invitation_received Ali")
	a.sent.Expect(t, "hafsa@example.com"+newInvitation, "sara@example.com"+newInvitation)
}

// M5-04, AC-6
func TestAnInvitationIsAnsweredOnlyOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	for _, status := range []string{"accepted", "rejected", "withdrawn", "expired", "closed"} {
		a.exec(t, "TRUNCATE invitations CASCADE")
		id := a.invite(t, ali, "Hafsa").ID
		a.answered(t, id, status, "")
		expect(t, a.answer(hafsa, id, "accept"), http.StatusConflict, tooLate)
		expect(t, a.answer(hafsa, id, "reject"), http.StatusConflict, tooLate)
		expect(t, a.answer(ali, id, "withdraw"), http.StatusConflict, tooLate)
		if got := a.query(t, "SELECT status FROM invitations"); got != status {
			t.Errorf("expected it to stay %s, got %s", status, got)
		}
	}
	a.expectConnections(t, hafsa)
}

// M5-04, AC-6
func TestOnlyTheFirstOfTwoAnswersCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	for range 5 { // the requests must overlap, so one try could miss a mistake
		id := a.invite(t, ali, "Hafsa").ID
		var group sync.WaitGroup
		statuses := make([]int, 4)
		for i, one := range []struct{ token, action string }{
			{hafsa, "accept"}, {hafsa, "accept"}, {hafsa, "reject"}, {ali, "withdraw"},
		} {
			group.Go(func() { statuses[i] = a.answer(one.token, id, one.action).Code })
		}
		group.Wait()
		worked := 0
		for i, status := range statuses {
			if status == http.StatusOK || status == http.StatusNoContent {
				worked++
			} else if status != http.StatusConflict && (i != 3 || statuses[2] != http.StatusNoContent || status != http.StatusNotFound) {
				// Once she rejected him, she is not available to him any more (M5-05).
				t.Errorf("expected 409 for the others, got %v", statuses)
			}
		}
		events := a.query(t, "SELECT count(*)::text FROM invitation_events WHERE old_status = 'pending'")
		matches := a.query(t, `SELECT ((SELECT count(*) FROM connections) =
			(SELECT count(*) FROM invitations WHERE status = 'accepted'))::text`)
		if worked != 1 || events != "1" || matches != "true" {
			t.Fatalf("expected one answer, got %v, %s events, connected only if accepted: %s", statuses, events, matches)
		}
		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
	}
}

// M5-04, AC-7
func TestTheSamePersonIsInvitedTwiceIn30Days(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	hafsaID := a.id(t, "Hafsa")
	first := a.invite(t, ali, "Hafsa").ID
	a.answerWell(t, ali, first, "withdraw")
	a.expectCanInvite(t, ali, "Hafsa", true)
	a.answerWell(t, ali, a.invite(t, ali, "Hafsa").ID, "withdraw")

	a.expectCanInvite(t, ali, "Hafsa", false)
	expect(t, a.inviteID(ali, hafsaID), http.StatusConflict, twiceAlready)
	a.invite(t, ali, "Sara")                                         // it is about one person
	a.answerWell(t, hafsa, a.invite(t, hafsa, "Ali").ID, "withdraw") // and one direction

	sentAgo := func(ago string) {
		a.exec(t, "UPDATE invitations SET created_at = now() - $2::text::interval WHERE id = $1", first, ago)
	}
	sentAgo("29 days 23 hours 59 minutes")
	expect(t, a.inviteID(ali, hafsaID), http.StatusConflict, twiceAlready)
	sentAgo("30 days 1 minute")
	a.expectCanInvite(t, ali, "Hafsa", true)
	a.invite(t, ali, "Hafsa")
}

// M5-04, AC-8
func TestWhoReceivesAnInvitationIsToldWhoElseReadsTheChats(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.invite(t, ali, "Hafsa")
	expectReaders := func(want string) {
		t.Helper()
		body := a.send("GET", receivedURL, hafsa, "").Body.String()
		if !strings.Contains(body, `"chatReaders":`+want) || strings.Contains(body, "Usman") {
			t.Errorf("expected the readers %s without a name, got %s", want, body)
		}
	}
	expectReaders(`[]`)
	a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expectReaders(`["wali"]`)
}

// M5-04, AC-9
func TestConnectedPeopleDoNotInviteEachOther(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.answerWell(t, hafsa, a.invite(t, ali, "Hafsa").ID, "accept")
	expect(t, a.inviteID(ali, a.id(t, "Hafsa")), http.StatusConflict, alreadyConnected)
	expect(t, a.inviteID(hafsa, a.id(t, "Ali")), http.StatusConflict, alreadyConnected)
	a.expectCanInvite(t, ali, "Hafsa", false)
	a.expectCanInvite(t, hafsa, "Ali", false)
}

func TestAnInvitationWithSomeoneWhoIsNotAvailableIsNotAnswered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, ali, "Hafsa").ID
	a.change(t, "Ali", "profile_visibility = 'hidden'")
	expect(t, a.answer(hafsa, id, "accept"), http.StatusNotFound, notAvailable)
	expect(t, a.answer(hafsa, id, "reject"), http.StatusNotFound, notAvailable)
	a.change(t, "Ali", "profile_visibility = 'discoverable'")
	a.change(t, "Hafsa", "profile_visibility = 'hidden'")
	expect(t, a.answer(ali, id, "withdraw"), http.StatusNotFound, notAvailable)
	a.change(t, "Hafsa", "profile_visibility = 'discoverable'")
	a.expectList(t, sentURL, ali, "Hafsa pending")

	a.answered(t, id, "withdrawn", "") // the status must not tell more either
	a.change(t, "Hafsa", "profile_visibility = 'hidden'")
	expect(t, a.answer(ali, id, "withdraw"), http.StatusNotFound, notAvailable)
}

func TestConnectionsAreReadLikeTheInvitations(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.answerWell(t, hafsa, a.invite(t, ali, "Hafsa").ID, "accept")
	a.expectConnections(t, a.candidate(t, "Bilal", "male")) // nothing of someone else

	read := func(token string) *httptest.ResponseRecorder { return a.send("GET", connectionsURL, token, "") }
	expect(t, read(""), http.StatusUnauthorized, logInAgain)
	expect(t, read(a.signUp(t, "New", "candidate")), http.StatusConflict, noProfile)
	expect(t, read(a.represent(t, "Usman", "Ali", "wali", "read_conversations")), http.StatusForbidden, noPermission)
	if res := a.send("GET", connectionsURL+"?page=0", ali, ""); res.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for page 0, got %d", res.Code)
	}
	a.change(t, "Hafsa", "verification_status = 'expired'") // not available now
	a.expectConnections(t, ali)
	a.change(t, "Hafsa", "verification_status = 'verified'")
	a.expectConnections(t, ali, "Hafsa")
	a.exec(t, "UPDATE connections SET ended_at = now()")
	a.expectConnections(t, ali)
	a.expectConnections(t, hafsa)
	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, read(ali), http.StatusForbidden, verifyFirst)
}

func TestEveryConnectionIsOnExactlyOnePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.women(t, 25)
	// All at the same moment, so only a fixed order keeps the pages apart. He invited half.
	a.exec(t, `WITH accepted AS (
			INSERT INTO invitations (sender_id, recipient_id, account_id, status, answered_at)
			SELECT CASE WHEN n % 2 = 0 THEN his ELSE hers END, CASE WHEN n % 2 = 0 THEN hers ELSE his END, account, 'accepted', now()
			FROM (SELECT his.id AS his, hers.id AS hers, his.account_id AS account, row_number() OVER () AS n
				FROM candidates AS his, candidates AS hers WHERE his.first_name = 'Ali' AND hers.gender = 'female') AS pairs
			RETURNING id, sender_id, recipient_id)
		INSERT INTO connections (invitation_id, sender_id, recipient_id) SELECT id, sender_id, recipient_id FROM accepted`)
	a.exec(t, `INSERT INTO chats (candidate_id_1, candidate_id_2)
		SELECT least(sender_id, recipient_id), greatest(sender_id, recipient_id) FROM connections`) // as accepting does
	seen := map[string]bool{}
	for page, size := range map[string]int{"1": 20, "2": 5, "3": 0} {
		var list struct {
			Data []connection
			Meta struct{ Total int }
		}
		res := a.send("GET", connectionsURL+"?page="+page, ali, "")
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != size || list.Meta.Total != 25 {
			t.Errorf("page %s: expected %d of 25, got %d %s", page, size, res.Code, res.Body)
		}
		for _, one := range list.Data {
			seen[one.Candidate.ID] = true
		}
	}
	if len(seen) != 25 {
		t.Errorf("expected every connection on exactly one page, got %d", len(seen))
	}
}

func TestNothingIsAcceptedWhileThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.invite(t, ali, "Hafsa").ID
	a.exec(t, "INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, 1 FROM candidates WHERE first_name = 'Ali'")
	expect(t, a.answer(hafsa, id, "accept"), http.StatusServiceUnavailable, photosOff)
	a.expectList(t, sentURL, ali, "Hafsa pending") // so she can try again
	a.sent.Expect(t, "hafsa@example.com"+newInvitation)
}
