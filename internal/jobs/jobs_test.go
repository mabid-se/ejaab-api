package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

// world is a server with a clock that only moves when the test says so.
type world struct {
	Runner
	clock  time.Time
	runs   []string // when the job "daily" ran, such as "29 10:00"
	fail   error    // what "daily" answers
	emails []string // the Super Admins who were emailed
	text   string   // the subject and text of the last email
	down   bool     // the email service refuses everything
}

// newWorld starts on 28 December at 09:00, with one job that runs every day at 10:00.
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{clock: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)}
	resend := httptest.NewServer(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if w.down {
			res.WriteHeader(http.StatusInternalServerError)
			return
		}
		var email struct {
			To            []string
			Subject, Text string
		}
		if err := json.NewDecoder(req.Body).Decode(&email); err != nil {
			t.Errorf("wrong email request: %v", err)
		}
		w.emails = append(w.emails, email.To...)
		w.text = email.Subject + "\n" + email.Text
	}))
	t.Cleanup(resend.Close)
	w.Runner = Runner{
		Pool:  testdb.New(t),
		Email: notify.Resend{URL: resend.URL, From: "login@example.com"},
		Now:   func() time.Time { return w.clock },
		Jobs: []Job{{Name: "daily", Every: 24 * time.Hour, At: 10 * time.Hour, Run: func(context.Context) error {
			w.runs = append(w.runs, w.clock.Format("02 15:04"))
			return w.fail
		}}},
	}
	_, err := w.Pool.Exec(t.Context(), `INSERT INTO admin_users (email, role, deleted_at) VALUES
		('sana@example.com', 'super_admin', NULL), ('omar@example.com', 'super_admin', NULL),
		('bilal@example.com', 'admin', NULL), ('removed@example.com', 'super_admin', now())`)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// pass lets time go by. The real server looks once a minute. Every 5 minutes is enough
// here, and faster.
func (w *world) pass(t *testing.T, d time.Duration) {
	t.Helper()
	for end := w.clock.Add(d); w.clock.Before(end); {
		w.clock = w.clock.Add(5 * time.Minute)
		w.runDue(t.Context())
	}
}

func (w *world) expectRuns(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(w.runs, want) {
		t.Errorf("expected runs at %q, got %q", want, w.runs)
	}
	w.runs = nil
}

func (w *world) expectEmails(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(w.emails, want) {
		t.Errorf("expected emails to %q, got %q", want, w.emails)
	}
	w.emails = nil
}

// AC-1. Nothing is kept in memory between two looks, so every look is like a restart.
func TestADailyJobRunsOnceADay(t *testing.T) {
	w := newWorld(t)
	w.pass(t, 48*time.Hour)
	w.expectRuns(t, "28 10:00", "29 10:00")
}

// AC-2
func TestAJobThatWasMissedRunsOnceWhenTheServerIsBack(t *testing.T) {
	w := newWorld(t)
	w.pass(t, 2*time.Hour)
	w.expectRuns(t, "28 10:00")

	w.clock = time.Date(2026, 12, 31, 15, 30, 0, 0, time.UTC) // off for three days
	w.pass(t, 20*time.Hour)
	w.expectRuns(t, "31 15:35", "01 10:00")
}

// AC-2: the server doesn't wait a minute first.
func TestTheServerRunsDueJobsAsSoonAsItStarts(t *testing.T) {
	w := newWorld(t)
	w.runDue(t.Context())
	w.clock = w.clock.Add(5 * time.Hour)

	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	run := w.Jobs[0].Run
	w.Jobs[0].Run = func(ctx context.Context) error {
		defer stop()
		return run(ctx)
	}
	w.Start(ctx) // returns when the job has run
	w.expectRuns(t, "28 14:00")
}

// AC-3, AC-4
func TestAFailingJobIsTriedAgainAndThenTheSuperAdminsAreEmailed(t *testing.T) {
	w := newWorld(t)
	w.fail = errors.New("could not reach ali@example.com")

	w.pass(t, 70*time.Minute)
	w.expectRuns(t, "28 10:00", "28 10:05")
	w.expectEmails(t)

	w.pass(t, 23*time.Hour)
	w.expectRuns(t, "28 10:20")
	w.expectEmails(t, "omar@example.com", "sana@example.com")
	if !strings.Contains(w.text, "daily") || !strings.Contains(w.text, "server log") {
		t.Errorf("expected the job's name and where the cause is, got %q", w.text)
	}
	if strings.Contains(w.text, "ali@example.com") {
		t.Errorf("the email repeats the error, which can hold personal data: %q", w.text)
	}
}

// AC-3: a job that works the second time goes back to its normal time.
func TestAJobThatWorksAgainKeepsItsNormalTime(t *testing.T) {
	w := newWorld(t)
	w.fail = errors.New("fake failure")
	w.pass(t, time.Hour)
	w.fail = nil
	w.pass(t, 24*time.Hour)
	w.expectRuns(t, "28 10:00", "28 10:05", "29 10:00")
	w.expectEmails(t)
}

// AC-5
func TestAJobThatKeepsFailingGivesOneEmailADay(t *testing.T) {
	w := newWorld(t)
	w.Jobs[0].Every, w.Jobs[0].At = time.Hour, 0 // fails three times every hour
	w.fail = errors.New("fake failure")

	w.pass(t, 14*time.Hour) // until 23:00
	w.expectEmails(t, "omar@example.com", "sana@example.com")
	w.pass(t, 24*time.Hour)
	w.expectEmails(t, "omar@example.com", "sana@example.com")

	// It works once, so two new failures are not enough for an email.
	w.fail = nil
	w.pass(t, 2*time.Hour)
	w.runs = nil
	w.fail = errors.New("fake failure")
	w.pass(t, 70*time.Minute)
	w.expectRuns(t, "30 02:00", "30 02:05")
	w.expectEmails(t)
	w.pass(t, 10*time.Minute)
	w.expectEmails(t, "omar@example.com", "sana@example.com")
}

// AC-6
func TestACrashIsAFailureAndTheOtherJobsStillRun(t *testing.T) {
	w := newWorld(t)
	var crashes int
	w.Jobs = append([]Job{{Name: "crashing", Every: 24 * time.Hour, At: 10 * time.Hour, Run: func(context.Context) error {
		crashes++
		panic("fake crash")
	}}}, w.Jobs...)

	w.pass(t, 2*time.Hour)
	if crashes != 3 {
		t.Errorf("expected 3 tries, got %d", crashes)
	}
	w.expectRuns(t, "28 10:00")
	w.expectEmails(t, "omar@example.com", "sana@example.com")
}

// AC-7
func TestTwoServersRunAJobOnlyOnce(t *testing.T) {
	w := newWorld(t)
	w.runDue(t.Context())
	w.clock = w.clock.Add(time.Hour)

	run := w.Jobs[0].Run
	w.Jobs[0].Run = func(ctx context.Context) error {
		if len(w.runs) == 0 {
			w.runs = append(w.runs, "first server")
			w.runDue(ctx) // the second server looks while the first one is busy
			return nil
		}
		return run(ctx)
	}
	w.runDue(t.Context())
	w.runDue(t.Context()) // and once more when it is done
	w.expectRuns(t, "first server")
}

// AC-8
func TestTheRunnerKeepsGoingWithoutEmailOrDatabase(t *testing.T) {
	w := newWorld(t)
	w.fail = errors.New("fake failure")
	w.down = true
	w.pass(t, 2*time.Hour)
	w.expectRuns(t, "28 10:00", "28 10:05", "28 10:20")

	// Nobody got the email, so it is sent the next time, also on the same day.
	w.down = false
	w.Jobs[0].Every, w.Jobs[0].At = time.Hour, 0
	w.pass(t, 24*time.Hour)
	w.expectEmails(t, "omar@example.com", "sana@example.com")
	w.runs = nil

	working := w.Pool
	broken, err := pgxpool.New(t.Context(), "postgresql://ejaab_owner:dummyPassword123@127.0.0.1:1/ejaab")
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	w.Pool = broken
	w.pass(t, 5*time.Minute)
	w.expectRuns(t)

	w.Pool, w.fail = working, nil
	w.pass(t, 2*time.Hour)
	if len(w.runs) == 0 {
		t.Error("expected the job to run when the database is back")
	}
}
