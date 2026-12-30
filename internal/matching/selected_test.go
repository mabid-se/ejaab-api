package matching

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	selectedURL   = "/api/v1/profile/selected-users"
	onlyCandidate = `{"errors":[],"message":"Only the candidate can change this.","statusCode":403}`
	listFull      = `{"errors":[],"message":"You can select up to 100 people. Please remove one first.","statusCode":409}`
)

// selectUser adds someone to the list of the user and expects that to work.
func (a *app) selectUser(t *testing.T, token, name string) {
	t.Helper()
	expect(t, a.send("PUT", selectedURL+"/"+a.id(t, name), token, ""), http.StatusNoContent, "")
}

// expectSelected checks who is on the list, in this order.
func (a *app) expectSelected(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", selectedURL, token, "")
	var list result
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	if got := list.names(); !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("expected %v, got %v and %+v", want, got, list.Meta)
	}
}

func TestACandidateSelectsPeopleAndRemovesThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, sara := a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")
	a.expectSelected(t, hafsa)

	a.selectUser(t, hafsa, "Ali")
	a.selectUser(t, hafsa, "Bilal")
	a.selectUser(t, hafsa, "Ali")              // again changes nothing
	a.expectSelected(t, hafsa, "Bilal", "Ali") // the newest first
	a.expectSelected(t, sara)
	a.expectSelected(t, ali) // he is not told, and has his own list

	remove := func(id string) {
		t.Helper()
		expect(t, a.send("DELETE", selectedURL+"/"+id, hafsa, ""), http.StatusNoContent, "")
	}
	a.selectUser(t, sara, "Ali")
	remove(a.id(t, "Ali"))
	remove(a.id(t, "Ali")) // already gone
	remove(nobody)
	remove("not-an-id")
	a.expectSelected(t, hafsa, "Bilal")
	a.expectSelected(t, sara, "Ali")
}

func TestRemovingSomeoneCountsFromTheirNextRequest(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "Hafsa", "female"), a.candidate(t, "Ali", "male")
	a.answerEverything(t, "Hafsa")
	a.setLevel(t, "Hafsa", "smoking", "selected_users")
	a.setLevel(t, "Hafsa", "residence", "selected_users")
	expectSmoking := func(want any) {
		t.Helper()
		if got := a.open(t, ali, "Hafsa")["careerAndLifestyle"].(map[string]any)["smoking"]; got != want {
			t.Errorf("expected smoking %v, got %v", want, got)
		}
	}
	expectSmoking(nil)
	a.selectUser(t, hafsa, "Ali")
	expectSmoking("never")

	// His card shows it too. While he is not verified, he sees only what is for everyone.
	card := a.find(t, ali, `{}`)
	if len(card.Data) != 1 || card.Data[0].City != "Lahore" {
		t.Errorf("expected her city on his card, got %+v", card)
	}
	a.change(t, "Ali", "verification_status = 'expired'")
	a.expectBlurredCard(t, ali, `{}`, `null`, `"Doctor"`)
	a.change(t, "Ali", "verification_status = 'verified'")

	expect(t, a.send("DELETE", selectedURL+"/"+a.id(t, "Ali"), hafsa, ""), http.StatusNoContent, "")
	expectSmoking(nil)
	if card := a.find(t, ali, `{}`); card.Data[0].City != "" {
		t.Errorf("expected no city on his card, got %+v", card)
	}
}

func TestSelectedPeopleWhoAreNotAvailableAreNotShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")
	a.selectUser(t, hafsa, "Ali")
	a.selectUser(t, hafsa, "Bilal")

	a.event(t, "Ali", "blocked", "Hafsa")
	a.expectSelected(t, hafsa, "Bilal")
	a.undo(t, "Ali", "blocked", "Hafsa")
	a.change(t, "Bilal", "profile_visibility = 'hidden'")
	a.expectSelected(t, hafsa, "Ali")
	a.change(t, "Bilal", "profile_visibility = 'discoverable'")
	a.expectSelected(t, hafsa, "Bilal", "Ali") // back again
}

func TestAtMost100PeopleAreSelected(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "Hafsa", "female")
	a.exec(t, `INSERT INTO accounts (email) SELECT 'man' || n || '@example.com' FROM generate_series(1, 99) AS n`)
	a.exec(t, `INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, email, 'male', '2000-01-01', 'verified', 'approved' FROM accounts WHERE email LIKE 'man%'`)
	a.exec(t, `INSERT INTO selected_users (candidate_id, selected_id)
		SELECT hers.id, his.id FROM candidates AS hers, candidates AS his WHERE hers.first_name = 'Hafsa' AND his.gender = 'male'`)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")

	seen := map[string]bool{}
	for page, size := range []int{20, 20, 20, 20, 19, 0} {
		var list result
		res := a.send("GET", selectedURL+"?page="+string(rune('1'+page)), hafsa, "")
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != size || list.Meta.Total != 99 {
			t.Errorf("page %d: expected %d of 99, got %d %+v", page+1, size, len(list.Data), list.Meta)
		}
		for _, one := range list.Data {
			seen[one.ID] = true
		}
	}
	if len(seen) != 99 {
		t.Errorf("expected everybody on exactly one page, got %d people", len(seen))
	}
	expectFieldError(t, a.send("GET", selectedURL+"?page=0", hafsa, ""), "page", "Please enter a page number from 1.")

	// Two at the same moment, with room for one.
	var one, two *httptest.ResponseRecorder
	aliURL, bilalURL := selectedURL+"/"+a.id(t, "Ali"), selectedURL+"/"+a.id(t, "Bilal")
	var group sync.WaitGroup
	group.Go(func() { one = a.send("PUT", aliURL, hafsa, "") })
	group.Go(func() { two = a.send("PUT", bilalURL, hafsa, "") })
	group.Wait()
	if one.Code != http.StatusNoContent {
		one, two, aliURL, bilalURL = two, one, bilalURL, aliURL
	}
	expect(t, one, http.StatusNoContent, "")
	expect(t, two, http.StatusConflict, listFull)

	expect(t, a.send("PUT", aliURL, hafsa, ""), http.StatusNoContent, "") // already on the list
	expect(t, a.send("DELETE", aliURL, hafsa, ""), http.StatusNoContent, "")
	expect(t, a.send("PUT", bilalURL, hafsa, ""), http.StatusNoContent, "")
}

func TestOnlyAVerifiedCandidateHasSelectedUsers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Ali", "male")
	id := a.id(t, "Ali")
	manager := a.represent(t, "Farhan", "Hafsa", "full_manager", "edit_profile", "upload_photos", "browse", "shortlist")
	expectAll := func(token string, status int, body string) {
		t.Helper()
		expect(t, a.send("GET", selectedURL, token, ""), status, body)
		expect(t, a.send("PUT", selectedURL+"/"+id, token, ""), status, body)
		expect(t, a.send("DELETE", selectedURL+"/"+id, token, ""), status, body)
	}

	expectAll("", http.StatusUnauthorized, logInAgain)
	expectAll(a.signUp(t, "New", "candidate"), http.StatusConflict, noProfile)
	expectAll(manager, http.StatusForbidden, onlyCandidate)
	a.change(t, "Hafsa", "verification_status = 'pending'")
	expectAll(hafsa, http.StatusForbidden, verifyFirst)
	a.pool.Close()
	expectAll(hafsa, http.StatusInternalServerError, generalError)
}

func TestTheListSaysWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Ali", "male")
	a.selectUser(t, hafsa, "Ali")
	a.addPhotos(t, "Ali")
	expect(t, a.send("GET", selectedURL, hafsa, ""), http.StatusServiceUnavailable, photosOff)
}
