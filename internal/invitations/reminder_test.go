package invitations

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/notify"
)

const waiting = ": An invitation is waiting for your answer."

// march returns this day of March 2027 at the time when the job runs.
func march(day int) time.Time { return time.Date(2027, time.March, day, 5, 0, 0, 0, time.UTC) }

// sentOn sets when an invitation was sent.
func (a *app) sentOn(t *testing.T, id string, at time.Time) {
	t.Helper()
	a.exec(t, "UPDATE invitations SET created_at = $2 WHERE id = $1", id, at)
}

// invited sends an invitation on the first of March, and forgets that the recipient was told.
func (a *app) invited(t *testing.T, sender, name string) (id string) {
	t.Helper()
	id = a.invite(t, sender, name).ID
	a.sentOn(t, id, march(1))
	a.sent.Expect(t, email(name)+newInvitation)
	return id
}

// remind does the job once at this moment and checks who was reminded.
func (a *app) remind(t *testing.T, at time.Time, want ...string) {
	t.Helper()
	a.now = at
	if err := a.runReminders(t.Context()); err != nil {
		t.Errorf("expected the job to work, got %v", err)
	}
	a.sent.Expect(t, want...)
}

func (a *app) runReminders(ctx context.Context) error {
	return RemindRecipients(a.notifier, func() time.Time { return a.now })(ctx)
}

// AC-1. The representatives hear nothing, because only the candidate can answer.
func TestTheRecipientIsRemindedAfter7AndAfter30Days(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.represent(t, "Farhan", "Sara", "full_manager", "send_invitations")
	a.invited(t, ali, "Sara")

	a.remind(t, march(8).Add(-time.Second))
	a.remind(t, march(8), "sara@example.com"+waiting)
	a.remind(t, march(9))
	a.remind(t, march(31).Add(-time.Second))
	a.remind(t, march(31), "sara@example.com"+waiting)
	a.remind(t, march(32))
	a.remind(t, march(90))
}

// AC-2. A first and a second reminder can also be due together.
func TestSeveralInvitationsGiveOneReminderADay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal, usman := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male"), a.candidate(t, "Usman", "male")
	a.candidate(t, "Sara", "female")
	a.candidate(t, "Hafsa", "female")
	a.invited(t, ali, "Sara")
	a.invited(t, bilal, "Sara")
	a.invited(t, bilal, "Hafsa")
	a.remind(t, march(8), "sara@example.com"+waiting, "hafsa@example.com"+waiting)

	a.sentOn(t, a.invited(t, usman, "Sara"), march(24))
	a.remind(t, march(31), "sara@example.com"+waiting, "hafsa@example.com"+waiting)
	a.remind(t, march(32))
}

// AC-2: one that is only due when a failed job is tried again waits until tomorrow.
func TestASecondRunOnTheSameDayRemindsNobodyAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	a.candidate(t, "Sara", "female")
	a.invited(t, ali, "Sara")
	a.sentOn(t, a.invited(t, bilal, "Sara"), march(1).Add(3*time.Minute))

	a.remind(t, march(8), "sara@example.com"+waiting)
	a.remind(t, march(8).Add(5*time.Minute))
	a.remind(t, march(9), "sara@example.com"+waiting)
	a.remind(t, march(10))
}

// AC-3
func TestThereIsNoReminderAfterAnAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	women := map[string]string{}
	for _, name := range []string{"Sara", "Hafsa", "Laiba", "Nadia"} {
		women[name] = a.candidate(t, name, "female")
	}
	a.answerWell(t, women["Sara"], a.invited(t, ali, "Sara"), "accept")
	a.sent.Expect(t, "ali@example.com: An invitation was accepted.")
	a.answerWell(t, women["Hafsa"], a.invited(t, ali, "Hafsa"), "reject")
	a.answerWell(t, ali, a.invited(t, ali, "Laiba"), "withdraw")
	a.invited(t, ali, "Nadia")
	a.foundMatchWell(t, women["Nadia"], saysNothing)

	a.remind(t, march(8))
	a.remind(t, march(31))
}

// AC-3: she answers after the job has read who must be reminded.
func TestAnAnswerDuringTheJobStopsTheReminder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female"), a.candidate(t, "Hafsa", "female")
	toSara := a.invited(t, ali, "Sara")
	a.sentOn(t, a.invited(t, ali, "Hafsa"), march(1).Add(time.Minute)) // after Sara
	a.now = march(9)
	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(t.Context(), "UPDATE invitations SET status = 'rejected', answered_at = now() WHERE id = $1", toSara); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- a.runReminders(t.Context()) }()
	// The job now waits for her answer to be saved.
	for end := time.Now().Add(10 * time.Second); a.query(t, `SELECT count(*)::text FROM pg_locks
		WHERE NOT granted AND pg_backend_pid() <> pid AND transactionid = (SELECT transactionid FROM pg_locks
			WHERE locktype = 'transactionid' AND granted AND pid = $1)`, tx.Conn().PgConn().PID()) == "0"; {
		if time.Now().After(end) {
			t.Fatal("the job did not wait for the answer")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := <-done; err != nil {
		t.Error(err)
	}
	a.sent.Expect(t, "hafsa@example.com"+waiting)
}

// AC-4. She is reminded when he can be found again.
func TestThereIsNoReminderAboutSomeoneWhoIsNotAvailable(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	sara := a.candidate(t, "Sara", "female")
	a.invited(t, ali, "Sara")
	a.setVisibility(t, ali, "hidden")

	a.remind(t, march(8))
	a.sentOn(t, a.invited(t, bilal, "Sara"), march(2))
	a.remind(t, march(9), "sara@example.com"+waiting) // about Bilal, and it is not Ali's reminder
	a.setVisibility(t, ali, "discoverable")
	a.expectFound(t, searchURL, sara, "Ali", "Bilal")
	a.remind(t, march(10), "sara@example.com"+waiting)
	a.remind(t, march(11))
}

// AC-5: the time is saved first, so one that can't be sent is not repeated. The job stops
// there, so the others get their reminder when it is tried again.
func TestAJobThatStopsHalfwayRemindsNobodyTwice(t *testing.T) {
	// Not parallel: it reads the log, which every test shares.
	a := newApp(t)
	ali, _, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female"), a.candidate(t, "Hafsa", "female")
	a.invited(t, ali, "Sara")
	a.sentOn(t, a.invited(t, ali, "Hafsa"), march(1).Add(time.Minute)) // after Sara
	var logs bytes.Buffer
	normal := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(normal) })
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer down.Close()
	working := a.notifier

	a.now = march(9)
	a.notifier = notify.Service{Pool: a.pool, Email: notify.Resend{URL: down.URL}}
	if err := a.runReminders(t.Context()); err == nil || strings.Contains(err.Error(), "sara") {
		t.Errorf("expected an error without the email address, got %v", err)
	}

	a.notifier = working
	a.remind(t, march(9).Add(5*time.Minute), "hafsa@example.com"+waiting)
	if !strings.Contains(logs.String(), "count=0") || !strings.Contains(logs.String(), "count=1") {
		t.Errorf("expected the number of reminders in the log, got %q", logs.String())
	}
	if strings.Contains(logs.String(), "@example.com") || strings.Contains(logs.String(), a.id(t, "Hafsa")) {
		t.Errorf("the log says who was reminded: %q", logs.String())
	}
}

// AC-6
func TestTwoRemindersThatAreDueTogetherAreOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.invited(t, ali, "Sara")

	a.remind(t, march(40), "sara@example.com"+waiting)
	a.remind(t, march(41))
	a.remind(t, march(80))
}

// AC-7
func TestTheNextRunUsesTheChangedDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.invited(t, ali, "Sara")
	a.remind(t, march(6))

	a.exec(t, "UPDATE settings SET value = '5' WHERE key = 'invitation_reminder_days'")
	a.remind(t, march(6), "sara@example.com"+waiting)
	a.remind(t, march(11))
	a.exec(t, "UPDATE settings SET value = '10' WHERE key = 'invitation_second_reminder_days'")
	a.remind(t, march(11), "sara@example.com"+waiting)
}

// Sara's account is deleted, so there is nobody to remind.
func TestADeletedAccountIsNotReminded(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _ := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.invited(t, ali, "Sara")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'sara@example.com'")

	a.remind(t, march(8))
}

func TestTheReminderJobFailsWhenItCannotReadTheDatabase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, key := range []string{"invitation_reminder_days", "invitation_second_reminder_days"} {
		a.exec(t, "UPDATE settings SET value = '0' WHERE key = $1", key)
		if err := a.runReminders(t.Context()); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("expected an error that names %s, got %v", key, err)
		}
		a.exec(t, "UPDATE settings SET value = '7' WHERE key = $1", key)
	}
	a.pool.Close()
	if err := a.runReminders(t.Context()); err == nil {
		t.Error("expected an error without a database")
	}
}
