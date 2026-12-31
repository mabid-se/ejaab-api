package matching

import (
	"encoding/json"
	"fmt"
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
	recommendationsURL = "/api/v1/recommendations"
	noRecommendations  = `{"data":[],"meta":{"page":1,"pageSize":20,"total":0},"profileNotLive":false}`
	notLive            = `{"data":[],"meta":{"page":1,"pageSize":20,"total":0},"profileNotLive":true}`
)

// expectRecommended checks who is recommended, in this order.
func (a *app) expectRecommended(t *testing.T, token string, want ...string) {
	t.Helper()
	a.expectToday(t, recommendationsURL, token, want...)
}

// expectToday checks who is in one of the two lists of today, in this order.
func (a *app) expectToday(t *testing.T, url, token string, want ...string) {
	t.Helper()
	res := a.send("GET", url, token, "")
	var list result
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	if got := list.names(); !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("%s: expected %v, got %v and %+v", url, want, got, list.Meta)
	}
}

// AC-1. The whole answer is compared, so a score can't be in it.
func TestAUserReadsTheRecommendationsOfTheNight(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.prefer(t, "Ali", "sect", "preferred", "sunni")
	a.prefer(t, "Ali", "smoking", "preferred", "never")
	a.prefer(t, "Ali", "city", "preferred", a.option(t, "city", "Lahore"))
	a.prefer(t, "Hafsa", "country", "mandatory", "PK") // he must never read about this
	a.change(t, "Hafsa", "sect = 'sunni', smoking = 'never'")
	a.change(t, "Sara", "sect = 'sunni', smoking = 'regularly'")
	a.setLevel(t, "Sara", "sect", "only_me")
	a.addPhotos(t, "Hafsa")
	a.recommendWell(t, firstNight)

	// Hafsa has the higher score, so she comes first although Sara is newer.
	a.expectRecommended(t, ali, "Hafsa", "Sara")
	res := a.send("GET", recommendationsURL, ali, "")
	var answer struct{ Data []map[string]any }
	if err := json.Unmarshal(res.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	photo, _ := answer.Data[0]["photo"].(map[string]any)
	if link, _ := photo["url"].(string); link == "" || photo["blurred"] != false {
		t.Errorf("expected her photo, got %v", photo)
	}
	for _, one := range answer.Data {
		delete(one, "photo")
	}
	got, err := json.Marshal(answer.Data)
	if err != nil {
		t.Fatal(err)
	}
	card := func(name, points, summary string) string {
		return fmt.Sprintf(`{"age":26,"city":"Lahore","country":"PK","explanation":{"points":[%s],"summary":%q},"firstName":%q,"id":%q,"lastName":"Khan","profession":null,"relation":"none","shortlisted":false}`,
			points, summary, name, a.id(t, name))
	}
	want := "[" + card("Hafsa", `{"field":"city","result":"match","text":"Hafsa lives in Lahore, which fits what you prefer."},`+
		`{"field":"sect","result":"match","text":"Hafsa is Sunni, which fits what you prefer."},`+
		`{"field":"smoking","result":"match","text":"Hafsa never smokes, which fits what you prefer."}`, agreeOnAll) + "," +
		card("Sara", `{"field":"city","result":"match","text":"Sara lives in Lahore, which fits what you prefer."},`+
			`{"field":"smoking","result":"different","text":"Sara smokes regularly, which is different from what you prefer."}`, agreeOnSome) + "]"
	if string(got) != want {
		t.Errorf("expected\n%s\ngot\n%s", want, got)
	}
}

// AC-2
func TestASetIsMadeWhenThereIsNoneForToday(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.expectRecommended(t, ali) // nobody yet
	a.candidate(t, "Hafsa", "female")
	a.expectRecommended(t, ali, "Hafsa")
	a.candidate(t, "Sara", "female")
	a.expectRecommended(t, ali, "Hafsa") // the set of today stays the same
	a.recommendWell(t, firstNight)
	a.expectRecommended(t, ali, "Hafsa")

	a.now = firstNight.AddDate(0, 0, 1)
	a.expectRecommended(t, ali, "Sara", "Hafsa") // Sara is new to him
}

// AC-2
func TestRequestsAtTheSameMomentGiveTheSameSet(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	for n := range 15 {
		a.candidate(t, fmt.Sprintf("W%02d", n), "female")
	}
	// Saving takes a second, so the others come while the first set is not saved yet.
	a.exec(t, `CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(1); RETURN NULL; END $$`)
	a.exec(t, "CREATE TRIGGER slow AFTER INSERT ON recommendations FOR EACH STATEMENT EXECUTE FUNCTION slow()")

	var answers [3]*httptest.ResponseRecorder
	var group sync.WaitGroup
	group.Go(func() { answers[0] = a.send("GET", recommendationsURL, ali, "") })
	for a.query(t, "SELECT count(*)::text FROM pg_stat_activity WHERE wait_event = 'PgSleep'") == "0" {
		time.Sleep(10 * time.Millisecond) // until the first one is saving
	}
	a.candidate(t, "New", "female") // she would be first in every later set
	group.Go(func() { answers[1] = a.send("GET", recommendationsURL, ali, "") })
	group.Go(func() { answers[2] = a.send("GET", recommendationsURL, ali, "") })
	group.Wait()
	for _, res := range answers {
		expect(t, res, http.StatusOK, strings.TrimSpace(answers[0].Body.String()))
	}
	a.expectRecommended(t, ali, "W14", "W13", "W12", "W11", "W10", "W09", "W08", "W07", "W06", "W05")
}

// AC-3
func TestTheSetIsCheckedAgainEachTimeItIsOpened(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.prefer(t, "Ali", "smoking", "mandatory", "never")
	a.prefer(t, "Hafsa", "sect", "mandatory", "sunni")
	a.change(t, "Ali", "sect = 'sunni'")
	a.exec(t, "UPDATE candidates SET smoking = 'never' WHERE gender = 'female'")
	a.recommendWell(t, firstNight)
	a.expectRecommended(t, ali, "Sara", "Hafsa")
	a.candidate(t, "New", "female") // nobody takes an empty place
	a.change(t, "New", "smoking = 'never'")

	for _, c := range []struct{ name, change, back string }{
		{"Hafsa", "profile_visibility = 'hidden'", "profile_visibility = 'discoverable'"},
		{"Hafsa", "verification_status = 'expired'", "verification_status = 'verified'"},
		{"Hafsa", "smoking = 'regularly'", "smoking = 'never'"}, // fails his
		{"Ali", "sect = 'shia'", "sect = 'sunni'"},              // fails hers
	} {
		a.change(t, c.name, c.change)
		a.expectRecommended(t, ali, "Sara")
		a.change(t, c.name, c.back)
		a.expectRecommended(t, ali, "Sara", "Hafsa")
	}
	a.event(t, "Hafsa", "blocked", "Ali")
	a.expectRecommended(t, ali, "Sara")
	a.event(t, "Ali", "not_interested", "Sara")
	a.expectRecommended(t, ali)
	a.undo(t, "Ali", "not_interested", "Sara")
	a.expectRecommended(t, ali, "Sara")
}

// AC-8
func TestTheRecommendationsWaitForVerificationAndApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")
	a.expectRecommended(t, ali)
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusOK, noRecommendations)
	a.candidate(t, "Hafsa", "female")

	a.change(t, "Ali", "approval_status = 'pending'")
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusOK, notLive)
	a.change(t, "Ali", "approval_status = 'approved'")
	a.expectRecommended(t, ali, "Hafsa")
	a.expectRecommended(t, farhan, "Hafsa")
	a.change(t, "Ali", "approval_status = 'pending'") // also with a set for today
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusOK, notLive)

	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusForbidden, verifyFirst)
	a.change(t, "Ali", "verification_status = 'verified'")
	a.exec(t, "UPDATE representative_links SET permissions = '{shortlist}'")
	expect(t, a.send("GET", recommendationsURL, farhan, ""), http.StatusForbidden, noPermission)
	expect(t, a.send("GET", recommendationsURL, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("GET", recommendationsURL, a.signUp(t, "New", "candidate"), ""), http.StatusConflict, noProfile)
	a.pool.Close()
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusInternalServerError, generalError)
}

func TestTheRecommendationsSayWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	expect(t, a.send("GET", recommendationsURL, ali, ""), http.StatusServiceUnavailable, photosOff)
}
