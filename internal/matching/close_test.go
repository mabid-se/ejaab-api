package matching

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	closeMatchesURL = "/api/v1/close-matches"
	missedUnnamed   = `{"field":null,"text":"One of your Mandatory preferences is not met."}`
)

// expectClose checks who is in the close matches, in this order.
func (a *app) expectClose(t *testing.T, token string, want ...string) {
	t.Helper()
	a.expectToday(t, closeMatchesURL, token, want...)
}

// moveTo changes the city of one candidate.
func (a *app) moveTo(t *testing.T, name, city string) {
	t.Helper()
	a.change(t, name, "city_id = $1::uuid", a.option(t, "city", city))
}

// expectMissed checks what the only close match says about the missed preference.
func (a *app) expectMissed(t *testing.T, token, want string) {
	t.Helper()
	res := a.send("GET", closeMatchesURL, token, "")
	var list struct {
		Data []struct{ Missed json.RawMessage }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != 1 {
		t.Fatalf("expected one close match, got %d %s", res.Code, res.Body)
	}
	if got := string(list.Data[0].Missed); got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}

// AC-1, AC-2, AC-3, AC-4 and AC-7
func TestACloseMatchMissesExactlyOneOfTheViewersOwnMandatoryPreferences(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.change(t, "Ali", "smoking = 'regularly'")
	a.prefer(t, "Ali", "city", "mandatory", a.option(t, "city", "Lahore"))
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.prefer(t, "Ali", "practice", "preferred", "practising")
	for _, name := range []string{"Fits", "Hafsa", "FailsHers", "MissesTwo", "LowScore"} {
		a.candidate(t, name, "female")
		a.change(t, name, "sect = 'sunni', practice = 'practising'")
		if name != "Fits" {
			a.moveTo(t, name, "Karachi")
		}
	}
	a.prefer(t, "FailsHers", "smoking", "mandatory", "never")
	a.change(t, "MissesTwo", "sect = 'shia'")
	a.change(t, "LowScore", "practice = 'not_practising'")
	bilal := a.candidate(t, "Bilal", "male") // without any Mandatory preference
	a.recommendWell(t, firstNight)

	a.expectClose(t, ali, "Hafsa")
	a.expectRecommended(t, ali, "Fits")
	a.expectClose(t, bilal)
}

// AC-5. The whole card is compared, so a score or her own preferences can't be in it.
func TestACloseMatchNamesTheMissedPreference(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "city", "mandatory", a.option(t, "city", "Lahore"))
	a.candidate(t, "Hafsa", "female")
	a.moveTo(t, "Hafsa", "Karachi")
	a.prefer(t, "Hafsa", "country", "mandatory", "PK")

	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusOK, fmt.Sprintf(
		`{"data":[{"age":26,"city":"Karachi","country":"PK","explanation":{"points":[`+
			`{"result":"different","field":"city","text":"Hafsa lives in Karachi rather than Lahore."}],"summary":%q},`+
			`"firstName":"Hafsa","id":%q,"lastName":"Khan",`+
			`"missed":{"field":"city","text":"Hafsa lives in Karachi, not in Lahore."},"photo":null,"profession":null,"relation":"none","shortlisted":false}],`+
			`"meta":{"page":1,"pageSize":20,"total":1},"profileNotLive":false}`, summaryNeutral, a.id(t, "Hafsa")))
}

// AC-5 and AC-6
func TestAMissedAnswerThatTheViewerMayNotSeeIsNotNamed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "smoking", "mandatory", "never")
	a.candidate(t, "Hafsa", "female")
	a.expectMissed(t, ali, missedUnnamed) // she did not answer
	a.change(t, "Hafsa", "smoking = 'regularly'")
	a.expectMissed(t, ali, `{"field":"smoking","text":"Hafsa smokes regularly, which is different from what you prefer."}`)
	a.setLevel(t, "Hafsa", "smoking", "only_me")
	a.expectMissed(t, ali, missedUnnamed)

	// The city is hidden together with the residence.
	a.exec(t, "DELETE FROM preferences")
	a.prefer(t, "Ali", "city", "mandatory", a.option(t, "city", "Lahore"))
	a.moveTo(t, "Hafsa", "Karachi")
	a.setLevel(t, "Hafsa", "residence", "only_me")
	a.expectMissed(t, ali, missedUnnamed)
}

// A set is for a day in Pakistan, but the shown age is counted in UTC. In the hours between,
// the missed age must not be called one that fits.
func TestAnAgeThatIsMissedOnlyInPakistanIsNotNamed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, maximum) SELECT id, 'age', 'mandatory', 29
		FROM candidates WHERE first_name = 'Ali'`)
	a.candidate(t, "Hafsa", "female")
	a.change(t, "Hafsa", "date_of_birth = '1996-12-31'") // 30 in Pakistan, and 29 in UTC
	a.expectMissed(t, ali, missedUnnamed)
}

// AC-8
func TestTheCloseMatchesAreMadeLikeTheRecommendations(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.exec(t, "UPDATE settings SET value = '2' WHERE key = 'daily_recommendations'")
	for _, name := range []string{"C1", "C2", "C3", "C4", "Blocked"} {
		a.candidate(t, name, "female")
	}
	a.event(t, "Blocked", "blocked", "Ali")
	for _, name := range []string{"R1", "R2", "R3"} {
		a.candidate(t, name, "female")
		a.change(t, name, "sect = 'sunni'")
	}
	a.recommendWell(t, firstNight)
	// The limit counts for each list.
	a.expectRecommended(t, ali, "R3", "R2")
	a.expectClose(t, ali, "C4", "C3")

	// Checked again when it is opened. Nobody takes an empty place.
	a.change(t, "C4", "sect = 'sunni'") // passes everything now
	a.expectClose(t, ali, "C3")
	a.change(t, "C4", "sect = NULL")
	a.prefer(t, "C4", "country", "mandatory", "AE") // he fails hers
	a.expectClose(t, ali, "C3")
	a.exec(t, "DELETE FROM preferences WHERE field = 'country'")
	a.expectClose(t, ali, "C4", "C3")
	a.mark(t, ali, "C3")
	a.expectClose(t, ali, "C4")

	// The next night, those who were never shown come first.
	a.now = firstNight.AddDate(0, 0, 1)
	a.recommendWell(t, a.now)
	a.expectRecommended(t, ali, "R1", "R3")
	a.expectClose(t, ali, "C2", "C1")

	// The same people can change to the other list.
	a.change(t, "C4", "sect = 'sunni'")
	a.change(t, "R2", "sect = 'shia'")
	a.now = firstNight.AddDate(0, 0, 2)
	a.recommendWell(t, a.now)
	a.expectRecommended(t, ali, "C4", "R3")
	a.expectClose(t, ali, "R2", "C2")
}

// AC-8
func TestCloseMatchesAreMadeWhenThereAreNoneForToday(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.change(t, "Sara", "sect = 'sunni'")
	a.recommendWell(t, firstNight)
	a.expectRecommended(t, ali, "Sara", "Hafsa")
	a.expectClose(t, ali)

	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.expectClose(t, ali, "Hafsa") // the same day
	a.expectRecommended(t, ali, "Sara")
}

func TestTheCloseMatchesWaitForVerificationAndApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusOK, noRecommendations)
	a.candidate(t, "Hafsa", "female")
	a.expectClose(t, farhan, "Hafsa")

	a.change(t, "Ali", "approval_status = 'pending'")
	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusOK, notLive)
	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusForbidden, verifyFirst)
	a.change(t, "Ali", "verification_status = 'verified'")
	a.exec(t, "UPDATE representative_links SET permissions = '{shortlist}'")
	expect(t, a.send("GET", closeMatchesURL, farhan, ""), http.StatusForbidden, noPermission)
	expect(t, a.send("GET", closeMatchesURL, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("GET", closeMatchesURL, a.signUp(t, "New", "candidate"), ""), http.StatusConflict, noProfile)
	a.pool.Close()
	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusInternalServerError, generalError)
}

func TestTheCloseMatchesSayWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	expect(t, a.send("GET", closeMatchesURL, ali, ""), http.StatusServiceUnavailable, photosOff)
}

// Not parallel, because it replaces the log of the whole program.
func TestTheJobLogsOnlyHowManyHaveCloseMatches(t *testing.T) {
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.candidate(t, "Hafsa", "female")
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)
	a.recommendWell(t, firstNight)

	// She fails his preference, so neither is recommended. She has none, so only he has close matches.
	if !strings.Contains(log.String(), "made=2 empty=2 failed=0 closeMatches=1") {
		t.Errorf("expected the counts in the log, got %s", &log)
	}
	for _, word := range []string{"Ali", "Hafsa", a.id(t, "Ali"), a.id(t, "Hafsa"), "sect", "sunni"} {
		if strings.Contains(log.String(), word) {
			t.Errorf("the log has %q: %s", word, &log)
		}
	}
}
