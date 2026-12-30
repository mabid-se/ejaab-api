package matching

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const notInterestedURL = "/api/v1/not-interested"

func markURL(id string) string { return "/api/v1/candidates/" + id + "/not-interested" }

// mark marks someone as "Not interested" and expects that to work.
func (a *app) mark(t *testing.T, token, name string) {
	t.Helper()
	expect(t, a.send("PUT", markURL(a.id(t, name)), token, ""), http.StatusNoContent, "")
}

// expectMarked checks who is on the list, in this order, each as "name by representative".
func (a *app) expectMarked(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", notInterestedURL, token, "")
	var list struct {
		Data []struct {
			card
			MarkedBy *string
			MarkedAt time.Time
		}
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		text := one.FirstName
		if one.MarkedBy != nil {
			text += " by " + *one.MarkedBy
		}
		got = append(got, text)
		if age := time.Since(one.MarkedAt); one.ID == "" || age < -time.Minute || age > time.Minute {
			t.Errorf("expected an ID and the moment of marking, got %+v", one)
		}
	}
	if !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("expected %v, got %v and %+v", want, got, list.Meta)
	}
}

// AC-4, AC-5 and AC-7
func TestACandidateMarksSomeoneAndUndoesIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.expectRecommended(t, ali, "Sara", "Hafsa")
	a.expectMarked(t, ali)

	a.mark(t, ali, "Hafsa")
	a.mark(t, ali, "Hafsa") // twice is one entry
	a.expectMarked(t, ali, "Hafsa")
	a.expectRecommended(t, ali, "Sara")
	a.expectFound(t, ali, `{}`, "Sara")
	// She is not told, and nothing changes for her.
	a.expectMarked(t, hafsa)
	a.expectFound(t, hafsa, `{}`, "Ali")
	a.expectRecommended(t, hafsa, "Ali")
	a.open(t, hafsa, "Ali")
	a.mark(t, ali, "Sara")
	a.expectMarked(t, ali, "Sara", "Hafsa") // the newest first

	undo := func(id string) {
		t.Helper()
		expect(t, a.send("DELETE", markURL(id), ali, ""), http.StatusNoContent, "")
	}
	a.mark(t, hafsa, "Ali")
	undo(a.id(t, "Hafsa"))
	undo(a.id(t, "Hafsa")) // already undone
	undo(nobody)
	undo("not-an-id")
	a.expectMarked(t, ali, "Sara")
	a.expectMarked(t, hafsa, "Ali") // hers is apart
	a.expectRecommended(t, ali, "Hafsa")
	a.expectFound(t, ali, `{}`, "Hafsa")

	a.mark(t, ali, "Hafsa") // again, after it was undone. The old row stays
	a.expectMarked(t, ali, "Hafsa", "Sara")
	if rows := a.query(t, `SELECT count(*)::text FROM relationship_events JOIN candidates ON candidates.id = candidate_id
		WHERE first_name = 'Ali'`); rows != "3" {
		t.Errorf("expected 3 rows of Ali, got %s", rows)
	}
}

// AC-7
func TestMarkingTwiceAtTheSameMomentIsOneEntry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	url := markURL(a.id(t, "Hafsa"))
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { expect(t, a.send("PUT", url, ali, ""), http.StatusNoContent, "") })
	}
	group.Wait()
	a.expectMarked(t, ali, "Hafsa")
}

// AC-6
func TestARepresentativeWhoMayShortlistMarksAndUndoes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse", "shortlist")
	a.exec(t, "UPDATE representatives SET last_name = 'Ahmed'")

	a.mark(t, farhan, "Hafsa")
	a.mark(t, ali, "Hafsa") // it stays the mark of Farhan
	a.mark(t, ali, "Sara")
	a.expectMarked(t, ali, "Sara", "Hafsa by Farhan Ahmed")
	a.expectMarked(t, farhan, "Sara", "Hafsa by Farhan Ahmed")
	expect(t, a.send("DELETE", markURL(a.id(t, "Sara")), farhan, ""), http.StatusNoContent, "")
	a.expectMarked(t, ali, "Hafsa by Farhan Ahmed")

	hafsa := markURL(a.id(t, "Hafsa"))
	a.exec(t, "UPDATE representative_links SET permissions = '{browse}'")
	a.expectMarked(t, farhan, "Hafsa by Farhan Ahmed")
	expect(t, a.send("PUT", hafsa, farhan, ""), http.StatusForbidden, noPermission)
	expect(t, a.send("DELETE", hafsa, farhan, ""), http.StatusForbidden, noPermission)
	a.exec(t, "UPDATE representative_links SET permissions = '{shortlist}'")
	expect(t, a.send("GET", notInterestedURL, farhan, ""), http.StatusForbidden, noPermission)
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	a.expectMarked(t, ali, "Hafsa by Farhan Ahmed") // also after his access ended
}

func TestWhoIsNotAvailableCanNotBeMarkedAndIsNotOnTheList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.mark(t, ali, "Hafsa")
	a.event(t, "Hafsa", "blocked", "Ali")
	a.change(t, "Sara", "profile_visibility = 'hidden'")

	a.expectMarked(t, ali)
	for _, id := range []string{a.id(t, "Hafsa"), a.id(t, "Sara"), a.id(t, "Ali"), a.id(t, "Bilal"), nobody, "not-an-id"} {
		expect(t, a.send("PUT", markURL(id), ali, ""), http.StatusNotFound, notAvailable)
	}
	a.undo(t, "Hafsa", "blocked", "Ali")
	a.expectMarked(t, ali, "Hafsa")
}

func TestEveryMarkedPersonIsOnExactlyOnePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	// Marked at the same moment, so only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO accounts (email) SELECT 'woman' || n || '@example.com' FROM generate_series(1, 45) AS n`)
	a.exec(t, `INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, email, 'female', '2000-01-01', 'verified', 'approved' FROM accounts WHERE email LIKE 'woman%'`)
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT his.id, hers.id, 'not_interested', his.account_id FROM candidates AS his, candidates AS hers
		WHERE his.first_name = 'Ali' AND hers.gender = 'female'`)
	seen := map[string]bool{}
	for page, size := range []int{20, 20, 5, 0} {
		var list result
		res := a.send("GET", notInterestedURL+"?page="+string(rune('1'+page)), ali, "")
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || list.Data == nil || len(list.Data) != size ||
			list.Meta.Total != 45 || list.Meta.Page != page+1 {
			t.Errorf("page %d: expected %d of 45, got %d %+v", page+1, size, len(list.Data), list.Meta)
		}
		for _, one := range list.Data {
			seen[one.ID] = true
		}
	}
	if len(seen) != 45 {
		t.Errorf("expected everybody on exactly one page, got %d people", len(seen))
	}
	expectFieldError(t, a.send("GET", notInterestedURL+"?page=0", ali, ""), "page", "Please enter a page number from 1.")
}

// AC-8
func TestOnlyVerifiedUsersMarkPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	url := markURL(a.id(t, "Hafsa"))
	expectAll := func(token string, status int, body string) {
		t.Helper()
		expect(t, a.send("GET", notInterestedURL, token, ""), status, body)
		expect(t, a.send("PUT", url, token, ""), status, body)
		expect(t, a.send("DELETE", url, token, ""), status, body)
	}
	expectAll("", http.StatusUnauthorized, logInAgain)
	expectAll(a.signUp(t, "New", "candidate"), http.StatusConflict, noProfile)
	a.change(t, "Ali", "verification_status = 'pending'")
	expectAll(ali, http.StatusForbidden, verifyFirst)
	a.pool.Close()
	expectAll(ali, http.StatusInternalServerError, generalError)
}

func TestTheNotInterestedListSaysWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.mark(t, ali, "Hafsa")
	a.addPhotos(t, "Hafsa")
	expect(t, a.send("GET", notInterestedURL, ali, ""), http.StatusServiceUnavailable, photosOff)
}
