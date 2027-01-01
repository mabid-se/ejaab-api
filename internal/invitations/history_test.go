package invitations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

const historyURL = "/api/v1/invitations/history"

type entry struct {
	At     time.Time
	Action string
	By     *struct {
		Name        string
		IsCandidate bool
	}
	Candidate *struct{ ID, FirstName string }
}

// text writes an entry as "invitation_sent Hafsa by Farhan Ahmed (representative)".
func (e entry) text() string {
	text := e.Action
	if e.Candidate != nil {
		text += " " + e.Candidate.FirstName
	}
	if e.By != nil {
		text += " by " + e.By.Name
		if !e.By.IsCandidate {
			text += " (representative)"
		}
	}
	return text
}

// history reads one page of the history, and how many entries there are on all pages.
func (a *app) history(t *testing.T, token, page string) (entries []entry, total int) {
	t.Helper()
	res := a.send("GET", historyURL+"?page="+page, token, "")
	var list struct {
		Data []entry
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil || list.Meta.PageSize != 50 {
		t.Fatalf("expected 200 and the history, got %d %s", res.Code, res.Body)
	}
	return list.Data, list.Meta.Total
}

// expectHistory checks the whole history, the newest entry first.
func (a *app) expectHistory(t *testing.T, token string, want ...string) {
	t.Helper()
	entries, total := a.history(t, token, "1")
	var got []string
	for _, one := range entries {
		got = append(got, one.text())
	}
	if !slices.Equal(got, want) || total != len(want) {
		t.Errorf("expected %q, got %q of %d", want, got, total)
	}
}

// M5-11, AC-1, AC-2 and AC-6
func TestTheHistorySaysWhoSentAnInvitation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	a.expectHistory(t, ali)
	a.invite(t, farhan, "Hafsa")
	a.invite(t, ali, "Sara")

	const byAli, byFarhan = "invitation_sent Sara by Ali Khan", "invitation_sent Hafsa by Farhan Ahmed (representative)"
	a.expectHistory(t, ali, byAli, byFarhan)
	a.expectHistory(t, farhan, byAli, byFarhan)
	a.expectHistory(t, hafsa, "invitation_received Ali") // not who sent it for him
	entries, _ := a.history(t, ali, "1")
	if age := time.Since(entries[0].At); age < -time.Minute || age > time.Minute || entries[0].Candidate.ID != a.id(t, "Sara") {
		t.Errorf("expected the moment of sending and the ID of Sara, got %+v", entries[0])
	}

	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	a.expectHistory(t, ali, byAli, byFarhan)
}

// answered adds what a later slice does to an invitation. by is an email, or empty for the system.
func (a *app) answered(t *testing.T, invitationID, status, by string) {
	t.Helper()
	a.exec(t, "UPDATE invitations SET status = $2, answered_at = now() WHERE id = $1", invitationID, status)
	a.exec(t, `INSERT INTO invitation_events (invitation_id, old_status, new_status, account_id)
		VALUES ($1, 'pending', $2, (SELECT id FROM accounts WHERE email = $3))`, invitationID, status, by)
}

// did adds what one candidate did about another.
func (a *app) did(t *testing.T, name, kind, other string) {
	t.Helper()
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT one.id, other.id, $2, one.account_id FROM candidates AS one, candidates AS other
		WHERE one.first_name = $1 AND other.first_name = $3`, name, kind, other)
}

// undid undoes everything of this kind that a candidate did.
func (a *app) undid(t *testing.T, name, kind, byEmail string) {
	t.Helper()
	a.exec(t, `UPDATE relationship_events SET undone_at = now(), undone_account_id = (SELECT id FROM accounts WHERE email = $3)
		WHERE kind = $2 AND candidate_id = (SELECT id FROM candidates WHERE first_name = $1)`, name, kind, byEmail)
}

// M5-11, AC-3
func TestSendingIsRecordedTogetherWithTheInvitation(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	a.candidate(t, "Hafsa", "female")
	id := a.invite(t, farhan, "Hafsa").ID
	if got := a.query(t, `SELECT concat_ws(' ', invitation_id, coalesce(old_status, 'none'), new_status, email)
		FROM invitation_events JOIN accounts ON accounts.id = account_id`); got != id+" none pending farhan@example.com" {
		t.Errorf("expected one saved event of Farhan, got %q", got)
	}
	// A refused invitation leaves nothing behind.
	if res := a.inviteID(farhan, a.id(t, "Hafsa")); res.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d %s", res.Code, res.Body)
	}
	if got := a.query(t, "SELECT count(*)::text FROM invitation_events"); got != "1" {
		t.Errorf("expected one event, got %s", got)
	}
}

// M5-11, AC-3 and AC-4
func TestEachSideReadsOnlyWhatItMayKnowOfAnAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	for _, c := range []struct{ status, by, his, hers string }{
		{"accepted", "hafsa@example.com", "invitation_accepted Hafsa", "invitation_accepted Ali by Hafsa Khan"},
		{"rejected", "hafsa@example.com", "", "invitation_rejected Ali by Hafsa Khan"},
		{"withdrawn", "ali@example.com", "invitation_withdrawn Hafsa by Ali Khan", ""},
		{"closed", "ali@example.com", "invitation_closed Hafsa by Ali Khan", ""},
		{"closed", "hafsa@example.com", "", "invitation_closed Ali by Hafsa Khan"},
		{"expired", "", "invitation_expired Hafsa", "invitation_expired Ali"},
	} {
		a.exec(t, "TRUNCATE invitations CASCADE")
		a.answered(t, a.invite(t, ali, "Hafsa").ID, c.status, c.by)
		his, hers := []string{"invitation_sent Hafsa by Ali Khan"}, []string{"invitation_received Ali"}
		if c.his != "" {
			his = append([]string{c.his}, his...)
		}
		if c.hers != "" {
			hers = append([]string{c.hers}, hers...)
		}
		a.expectHistory(t, ali, his...)
		a.expectHistory(t, hafsa, hers...)
	}
}

// M5-11, AC-4, AC-5 and AC-8
func TestNobodyReadsThatTheyWereLeftBlockedOrHiddenFrom(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	mother := a.represent(t, "Nadia", "Hafsa", "full_manager", "send_invitations")
	a.invite(t, ali, "Hafsa")

	received := "invitation_received Ali"
	hers := []string{received}
	for _, c := range []struct{ kind, entry string }{
		{"rejected", ""}, // the invitation says it already
		{"not_interested", ""},
		{"hidden_from", "hidden_from Ali by Hafsa Khan"},
		{"connection_ended", "connection_ended Ali by Hafsa Khan"},
	} {
		a.did(t, "Hafsa", c.kind, "Ali")
		if c.entry != "" {
			hers = append([]string{c.entry}, hers...)
		}
		a.expectHistory(t, hafsa, hers...)
	}
	// The name is gone, exactly as when she hides her profile.
	a.expectHistory(t, ali, "invitation_sent by Ali Khan")
	a.expectHistory(t, farhan, "invitation_sent by Ali Khan")
	a.expectHistory(t, mother, "connection_ended Ali by Hafsa Khan", received)

	// Now neither finds the other, but she still sees whom she blocked.
	a.did(t, "Hafsa", "blocked", "Ali")
	a.expectHistory(t, hafsa, "blocked Ali by Hafsa Khan", "connection_ended by Hafsa Khan", "hidden_from Ali by Hafsa Khan", "invitation_received")
	a.expectHistory(t, mother, "connection_ended by Hafsa Khan", "invitation_received")
	a.expectHistory(t, ali, "invitation_sent by Ali Khan")

	a.undid(t, "Hafsa", "blocked", "hafsa@example.com")
	a.undid(t, "Hafsa", "hidden_from", "nadia@example.com") // her invitation undid it
	a.undid(t, "Hafsa", "connection_ended", "nadia@example.com")
	a.undid(t, "Hafsa", "rejected", "nadia@example.com")
	a.expectHistory(t, hafsa, "shown_to Ali by Nadia Ahmed (representative)", "unblocked Ali by Hafsa Khan",
		"blocked Ali by Hafsa Khan", "connection_ended Ali by Hafsa Khan", "hidden_from Ali by Hafsa Khan", received)
	a.expectHistory(t, mother, "connection_ended Ali by Hafsa Khan", received)
	a.expectHistory(t, ali, "invitation_sent Hafsa by Ali Khan")

	a.change(t, "Hafsa", "profile_visibility = 'hidden'")
	a.expectHistory(t, ali, "invitation_sent by Ali Khan")
}

func TestOnlyVerifiedUsersReadTheirOwnHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	a.candidate(t, "Hafsa", "female")
	a.invite(t, ali, "Hafsa")
	a.expectHistory(t, bilal) // nothing of someone else

	read := func(token string) *httptest.ResponseRecorder { return a.send("GET", historyURL, token, "") }
	expect(t, read(""), http.StatusUnauthorized, logInAgain)
	expect(t, read(a.signUp(t, "New", "candidate")), http.StatusConflict, noProfile)
	expect(t, read(a.represent(t, "Usman", "Ali", "wali", "read_conversations")), http.StatusForbidden, noPermission)
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, read(ali), http.StatusForbidden, verifyFirst)
	expect(t, read(farhan), http.StatusForbidden, heMustVerify)
}

// M5-11, AC-7
func TestTheHistoryCanNotBeChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if res := a.send(method, historyURL, ali, `{}`); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: expected 405, got %d", method, res.Code)
		}
	}
}

func TestTheHistoryHas50EntriesToAPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	// 30 blocks that were undone, all at the same moment, so only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO relationship_events (id, candidate_id, other_candidate_id, kind, account_id, created_at, undone_at)
		SELECT gen_random_uuid(), his.id, hers.id, 'blocked', his.account_id, '2027-01-01', '2027-01-01'
		FROM candidates AS his, candidates AS hers, generate_series(1, 30)
		WHERE his.first_name = 'Ali' AND hers.first_name = 'Hafsa'`)
	count := map[string]int{}
	for page, size := range map[string]int{"1": 50, "2": 10, "3": 0} {
		entries, total := a.history(t, ali, page)
		if len(entries) != size || total != 60 {
			t.Errorf("page %s: expected %d of 60, got %d of %d", page, size, len(entries), total)
		}
		for _, one := range entries {
			count[one.Action]++
		}
	}
	if count["blocked"] != 30 || count["unblocked"] != 30 {
		t.Errorf("expected every entry on exactly one page, got %v", count)
	}
	if res := a.send("GET", historyURL+"?page=0", ali, ""); res.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for page 0, got %d", res.Code)
	}
}
