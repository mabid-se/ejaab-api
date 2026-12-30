package matching

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// firstNight is when the job runs: 03:00 on 31 December in Pakistan.
var firstNight = time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC)

// recommend runs the job at this moment.
func (a *app) recommend(t *testing.T, now time.Time) error {
	t.Helper()
	return RecommendDaily(a.pool, func() time.Time { return now })(t.Context())
}

// recommendWell runs the job and expects that to work.
func (a *app) recommendWell(t *testing.T, now time.Time) {
	t.Helper()
	if err := a.recommend(t, now); err != nil {
		t.Fatal(err)
	}
}

// expectSet checks who is in the set of a day, in this order, with the places from 1.
func (a *app) expectSet(t *testing.T, viewer, day string, want ...string) {
	t.Helper()
	var places []string
	for i, name := range want {
		places = append(places, fmt.Sprint(i+1, " ", name))
	}
	got := a.query(t, `SELECT coalesce(string_agg(place || ' ' || candidates.first_name, ', ' ORDER BY place), '')
		FROM recommendations JOIN candidates ON candidates.id = candidate_id
		WHERE list = 'recommended' AND shown_on = $2::text::date AND viewer_id = (SELECT id FROM candidates WHERE first_name = $1)`, viewer, day)
	if got != strings.Join(places, ", ") {
		t.Errorf("%s on %s: expected %q, got %q", viewer, day, strings.Join(places, ", "), got)
	}
}

// AC-1
func TestOnlyPeopleWhoFitEachOtherAreRecommended(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.change(t, "Ali", "smoking = 'regularly', living_arrangement = 'separate_home'")
	a.prefer(t, "Ali", "sect", "mandatory", "sunni")
	a.prefer(t, "Ali", "city", "preferred", a.option(t, "city", "Lahore"))
	a.prefer(t, "Ali", "practice", "preferred", "practising")
	a.prefer(t, "Ali", "livingArrangement", "preferred")
	for _, name := range []string{"Fits", "FailsHis", "FailsHers", "LowScore"} {
		a.candidate(t, name, "female")
		a.change(t, name, "sect = 'sunni', practice = 'practising', living_arrangement = 'flexible'")
	}
	a.change(t, "FailsHis", "sect = 'shia'")
	a.prefer(t, "FailsHers", "smoking", "mandatory", "never")
	// One of three is 33%.
	a.change(t, "LowScore", "practice = 'not_practising', living_arrangement = 'with_my_family'")
	a.candidate(t, "Bilal", "male")

	a.recommendWell(t, firstNight)

	a.expectSet(t, "Ali", "2026-12-31", "Fits")
	// The score of the viewer counts, not the one of the other person. She has no preferences.
	a.expectSet(t, "LowScore", "2026-12-31", "Bilal", "Ali")
	a.expectSet(t, "FailsHers", "2026-12-31")

	a.exec(t, "UPDATE settings SET value = '30' WHERE key = 'min_match_score'")
	a.recommendWell(t, firstNight.AddDate(0, 0, 1))
	a.expectSet(t, "Ali", "2027-01-01", "LowScore", "Fits") // she is new to him
}

// AC-2, AC-3 and AC-8
func TestTheBestAndNewestComeFirstAndThenThoseShownLongestAgo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.prefer(t, "Ali", "sect", "preferred", "sunni")
	a.prefer(t, "Ali", "smoking", "preferred", "never")
	for n := 1; n <= 30; n++ {
		a.candidate(t, fmt.Sprintf("W%02d", n), "female")
	}
	a.change(t, "Ali", "sect = 'sunni'")
	a.exec(t, "UPDATE candidates SET sect = 'sunni' WHERE gender = 'female'")
	a.exec(t, "UPDATE candidates SET smoking = 'never' WHERE first_name IN ('W05', 'W10', 'W15', 'W20', 'W25', 'W30')")

	a.recommendWell(t, firstNight)
	a.expectSet(t, "Ali", "2026-12-31", "W30", "W25", "W20", "W15", "W10", "W05", "W29", "W28", "W27", "W26")
	a.recommendWell(t, firstNight.AddDate(0, 0, 1))
	a.expectSet(t, "Ali", "2027-01-01", "W24", "W23", "W22", "W21", "W19", "W18", "W17", "W16", "W14", "W13")

	// The last ten are still new, so they come first, although others have a better score.
	a.recommendWell(t, firstNight.AddDate(0, 0, 2))
	a.expectSet(t, "Ali", "2027-01-02", "W12", "W11", "W09", "W08", "W07", "W06", "W04", "W03", "W02", "W01")
	a.exec(t, "UPDATE settings SET value = '5' WHERE key = 'daily_recommendations'")
	a.candidate(t, "New", "female")
	a.change(t, "New", "sect = 'sunni'")
	a.recommendWell(t, firstNight.AddDate(0, 0, 3))
	a.expectSet(t, "Ali", "2027-01-03", "New", "W30", "W25", "W20", "W15")
	a.exec(t, "UPDATE settings SET value = '8' WHERE key = 'daily_recommendations'")
	a.recommendWell(t, firstNight.AddDate(0, 0, 4))
	a.expectSet(t, "Ali", "2027-01-04", "W10", "W05", "W29", "W28", "W27", "W26", "W24", "W23")
}

// AC-4, AC-5 and AC-6
func TestWhoMustNotBeFoundIsNeverRecommended(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Hidden", "male")
	a.change(t, "Hidden", "profile_visibility = 'hidden'")
	a.candidate(t, "Waiting", "male")
	a.change(t, "Waiting", "approval_status = 'pending'")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.event(t, "Sara", "rejected", "Ali")
	a.candidate(t, "Maryam", "female")
	a.event(t, "Ali", "not_interested", "Maryam")
	a.event(t, "Ali", "blocked", "Maryam")
	a.candidate(t, "Away", "female")
	a.change(t, "Away", "profile_visibility = 'found_match'")

	a.recommendWell(t, firstNight)
	a.expectSet(t, "Ali", "2026-12-31", "Hafsa")
	a.expectSet(t, "Sara", "2026-12-31", "Ali") // she rejected him, but he didn't exclude her
	for _, name := range []string{"Hidden", "Waiting", "Maryam", "Away"} {
		a.expectSet(t, name, "2026-12-31")
	}

	a.event(t, "Hafsa", "blocked", "Ali")
	a.recommendWell(t, firstNight.AddDate(0, 0, 1))
	a.expectSet(t, "Ali", "2027-01-01")
}

// AC-7 and AC-9. The log must not say who was recommended to whom. Not parallel, because it
// replaces the log of the whole program.
func TestASetThatFailsIsMadeWhenTheJobRunsAgain(t *testing.T) {
	a := newApp(t)
	for _, name := range []string{"Ali", "Bilal", "Usman"} {
		a.candidate(t, name, "male")
	}
	a.candidate(t, "Hafsa", "female")
	a.exec(t, `CREATE FUNCTION fail_for_bilal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.viewer_id = '`+a.id(t, "Bilal")+`' THEN RAISE EXCEPTION 'fake failure'; END IF;
		RETURN NEW; END $$`)
	a.exec(t, "CREATE TRIGGER fail BEFORE INSERT ON recommendations FOR EACH ROW EXECUTE FUNCTION fail_for_bilal()")
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)

	if err := a.recommend(t, firstNight); err == nil || !strings.Contains(err.Error(), "fake failure") {
		t.Errorf("expected an error with the cause, got %v", err)
	}
	a.expectSet(t, "Ali", "2026-12-31", "Hafsa")
	a.expectSet(t, "Bilal", "2026-12-31")
	a.expectSet(t, "Usman", "2026-12-31", "Hafsa")
	if !strings.Contains(log.String(), "made=3 empty=0 failed=1") {
		t.Errorf("expected the counts in the log, got %s", &log)
	}

	a.exec(t, "DROP TRIGGER fail ON recommendations")
	a.candidate(t, "Sara", "female") // newer, so she would be first in every set
	a.recommendWell(t, firstNight.Add(5*time.Minute))
	a.expectSet(t, "Ali", "2026-12-31", "Hafsa")
	a.expectSet(t, "Bilal", "2026-12-31", "Sara", "Hafsa")
	a.expectSet(t, "Usman", "2026-12-31", "Hafsa")
	for _, name := range []string{"Ali", "Bilal", "Usman", "Hafsa", "Sara"} {
		if strings.Contains(log.String(), name) || strings.Contains(log.String(), a.id(t, name)) {
			t.Errorf("the log names %s: %s", name, &log)
		}
	}
}

func TestTheDayStartsAtMidnightInPakistan(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.recommendWell(t, time.Date(2026, 12, 30, 18, 59, 0, 0, time.UTC))
	a.expectSet(t, "Ali", "2026-12-30", "Hafsa")
	a.recommendWell(t, time.Date(2026, 12, 30, 19, 0, 0, 0, time.UTC))
	a.expectSet(t, "Ali", "2026-12-31", "Hafsa")
}
