package matching

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const shortlistURL = "/api/v1/shortlist"

func saveURL(id string) string { return "/api/v1/candidates/" + id + "/shortlist" }

// save puts someone in the shortlist and expects that to work.
func (a *app) save(t *testing.T, token, name string) {
	t.Helper()
	expect(t, a.send("PUT", saveURL(a.id(t, name)), token, ""), http.StatusNoContent, "")
}

// expectShortlist checks who is in the shortlist, in this order, each as "name by representative".
func (a *app) expectShortlist(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", shortlistURL, token, "")
	var list struct {
		Data []struct {
			card
			AddedBy *string
			AddedAt time.Time
		}
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		text := one.FirstName
		if one.AddedBy != nil {
			text += " by " + *one.AddedBy
		}
		got = append(got, text)
		if age := time.Since(one.AddedAt); one.ID == "" || age < -time.Minute || age > time.Minute {
			t.Errorf("expected an ID and the moment of adding, got %+v", one)
		}
	}
	if !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("expected %v, got %v and %+v", want, got, list.Meta)
	}
}

// AC-1, AC-4, AC-5 and AC-9
func TestACandidateSavesSomeoneAndRemovesThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.expectShortlist(t, ali)

	a.save(t, ali, "Hafsa")
	a.save(t, ali, "Sara")
	a.save(t, ali, "Hafsa")                    // again: one entry, with the first date
	a.expectShortlist(t, ali, "Sara", "Hafsa") // the newest first
	a.expectFound(t, ali, `{}`, "Sara", "Hafsa")
	// Nothing tells her.
	a.expectShortlist(t, hafsa)
	a.expectFound(t, hafsa, `{}`, "Ali")
	a.save(t, hafsa, "Ali")

	for _, id := range []string{a.id(t, "Hafsa"), a.id(t, "Hafsa"), nobody, "not-an-id"} {
		expect(t, a.send("DELETE", saveURL(id), ali, ""), http.StatusNoContent, "")
	}
	a.expectShortlist(t, ali, "Sara")
	a.expectShortlist(t, hafsa, "Ali") // hers is apart
}

// AC-4
func TestSavingTwiceAtTheSameMomentIsOneEntry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	url := saveURL(a.id(t, "Hafsa"))
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { expect(t, a.send("PUT", url, ali, ""), http.StatusNoContent, "") })
	}
	group.Wait()
	a.expectShortlist(t, ali, "Hafsa")
}

// AC-2, AC-3, AC-4 and AC-5
func TestTheCandidateAndTheRepresentativesShareOneShortlist(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Laiba", "female")
	a.candidate(t, "Sara", "female")
	mother := a.represent(t, "Nadia", "Ali", "assistant", "browse", "shortlist")
	a.exec(t, "UPDATE representatives SET last_name = 'Ahmed'")
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")

	a.save(t, mother, "Laiba")
	a.save(t, ali, "Laiba") // she stays the one who added her
	a.save(t, ali, "Sara")
	a.expectShortlist(t, ali, "Sara", "Laiba by Nadia Ahmed")
	a.expectShortlist(t, mother, "Sara", "Laiba by Nadia Ahmed")
	expect(t, a.send("DELETE", saveURL(a.id(t, "Sara")), mother, ""), http.StatusNoContent, "")
	a.expectShortlist(t, ali, "Laiba by Nadia Ahmed")

	laiba := saveURL(a.id(t, "Laiba"))
	a.exec(t, "UPDATE representative_links SET permissions = '{browse}' WHERE role = 'assistant'")
	a.expectShortlist(t, mother, "Laiba by Nadia Ahmed")
	for _, token := range []string{mother, wali} {
		expect(t, a.send("PUT", laiba, token, ""), http.StatusForbidden, noPermission)
		expect(t, a.send("DELETE", laiba, token, ""), http.StatusForbidden, noPermission)
	}
	a.exec(t, "UPDATE representative_links SET permissions = '{shortlist}' WHERE role = 'assistant'")
	for _, token := range []string{mother, wali} {
		expect(t, a.send("GET", shortlistURL, token, ""), http.StatusForbidden, noPermission)
	}
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	a.expectShortlist(t, ali, "Laiba by Nadia Ahmed") // also after her access ended
	expect(t, a.send("PUT", laiba, mother, ""), http.StatusConflict, noProfile)
}

// AC-6
func TestWhoIsNotAvailableCanNotBeSavedAndIsNotInTheShortlist(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Laiba", "female")
	a.candidate(t, "Sara", "female")
	a.save(t, ali, "Laiba")
	a.save(t, ali, "Sara")
	a.event(t, "Laiba", "blocked", "Ali")
	a.change(t, "Sara", "profile_visibility = 'hidden'")

	a.expectShortlist(t, ali)
	for _, id := range []string{a.id(t, "Laiba"), a.id(t, "Sara"), a.id(t, "Ali"), a.id(t, "Bilal"), nobody, "not-an-id"} {
		expect(t, a.send("PUT", saveURL(id), ali, ""), http.StatusNotFound, notAvailable)
	}
	a.undo(t, "Laiba", "blocked", "Ali")
	a.expectShortlist(t, ali, "Laiba")
	a.change(t, "Sara", "profile_visibility = 'discoverable'")
	a.expectShortlist(t, ali, "Sara", "Laiba")
}

// AC-7
func TestTheLastChoiceBetweenShortlistAndNotInterestedCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.save(t, ali, "Hafsa")
	a.save(t, ali, "Sara")

	a.mark(t, ali, "Hafsa")
	a.expectShortlist(t, ali, "Sara")
	a.expectMarked(t, ali, "Hafsa")
	expect(t, a.send("DELETE", markURL(a.id(t, "Hafsa")), ali, ""), http.StatusNoContent, "")
	a.expectShortlist(t, ali, "Sara") // undoing the mark doesn't save her again

	a.mark(t, ali, "Hafsa")
	a.save(t, ali, "Hafsa")
	a.expectShortlist(t, ali, "Hafsa", "Sara")
	a.expectMarked(t, ali)
	a.expectFound(t, ali, `{}`, "Sara", "Hafsa")
}

// AC-7
func TestNobodyIsInBothListsAfterChoicesAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	id := a.id(t, "Hafsa")
	for range 10 {
		var group sync.WaitGroup
		for _, url := range []string{saveURL(id), markURL(id), saveURL(id), markURL(id)} {
			group.Go(func() { expect(t, a.send("PUT", url, ali, ""), http.StatusNoContent, "") })
		}
		group.Wait()
		if lists := a.query(t, `SELECT ((SELECT count(*) FROM shortlist)
			+ (SELECT count(*) FROM relationship_events WHERE undone_at IS NULL))::text`); lists != "1" {
			t.Fatalf("expected her in one list, got %s", lists)
		}
	}
}

// AC-8
func TestCardsAndProfilesSayWhoIsShortlisted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	bilal := a.candidate(t, "Bilal", "male")
	mother := a.represent(t, "Nadia", "Ali", "assistant", "browse", "shortlist")
	a.save(t, mother, "Hafsa")

	expectShortlisted := func(token, name string, want bool) {
		t.Helper()
		for _, res := range []*httptest.ResponseRecorder{a.search(token, `{}`), a.send("GET", recommendationsURL, token, "")} {
			var list struct{ Data []map[string]any }
			if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list.Data, func(one map[string]any) bool { return one["firstName"] == name })
			if i < 0 || list.Data[i]["shortlisted"] != want {
				t.Errorf("expected a card of %s with shortlisted %v, got %s", name, want, res.Body)
			}
		}
		if got := a.open(t, token, name)["shortlisted"]; got != want {
			t.Errorf("profile of %s: expected shortlisted %v, got %v", name, want, got)
		}
	}
	expectShortlisted(ali, "Hafsa", true)
	expectShortlisted(mother, "Hafsa", true)
	expectShortlisted(ali, "Sara", false)
	expectShortlisted(bilal, "Hafsa", false) // it is the list of Ali
	expectShortlisted(hafsa, "Ali", false)   // AC-9: she can't see it
	expect(t, a.send("DELETE", saveURL(a.id(t, "Hafsa")), ali, ""), http.StatusNoContent, "")
	expectShortlisted(ali, "Hafsa", false)
}

func TestEveryShortlistedPersonIsOnExactlyOnePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	// Saved at the same moment, so only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO accounts (email) SELECT 'woman' || n || '@example.com' FROM generate_series(1, 45) AS n`)
	a.exec(t, `INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, email, 'female', '2000-01-01', 'verified', 'approved' FROM accounts WHERE email LIKE 'woman%'`)
	a.exec(t, `INSERT INTO shortlist (candidate_id, shortlisted_id, account_id)
		SELECT his.id, hers.id, his.account_id FROM candidates AS his, candidates AS hers
		WHERE his.first_name = 'Ali' AND hers.gender = 'female'`)
	seen := map[string]bool{}
	for page, size := range []int{20, 20, 5, 0} {
		var list result
		res := a.send("GET", shortlistURL+"?page="+string(rune('1'+page)), ali, "")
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
	expectFieldError(t, a.send("GET", shortlistURL+"?page=0", ali, ""), "page", "Please enter a page number from 1.")
}

func TestOnlyVerifiedUsersHaveAShortlist(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	url := saveURL(a.id(t, "Hafsa"))
	expectAll := func(token string, status int, body string) {
		t.Helper()
		expect(t, a.send("GET", shortlistURL, token, ""), status, body)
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

func TestTheShortlistSaysWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.save(t, ali, "Hafsa")
	a.addPhotos(t, "Hafsa")
	expect(t, a.send("GET", shortlistURL, ali, ""), http.StatusServiceUnavailable, photosOff)
}
