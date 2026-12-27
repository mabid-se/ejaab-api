package accounts

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/notify"
)

const stillWaiting = "farhan@example.com: A profile you manage is still waiting for the candidate."

// daysPass makes every link this much older.
func (a *app) daysPass(t *testing.T, days string) {
	t.Helper()
	a.exec(t, "UPDATE links SET created_at = created_at - interval '"+days+" days', expires_at = expires_at - interval '"+days+" days'")
}

// remind does the daily job once and checks who was reminded.
func (a *app) remind(t *testing.T, want ...string) {
	t.Helper()
	if err := RemindRepresentatives(a.notifier)(t.Context()); err != nil {
		t.Errorf("expected the job to work, got %v", err)
	}
	a.notices.Expect(t, want...)
}

// AC-1, AC-3, AC-6: a second run, also after a crash, reminds nobody again.
func TestTheRepresentativeIsRemindedOnceAfter14Days(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	a.withDraft(t, "bilal@example.com") // he never made a link
	a.link(t, farhan)

	a.daysPass(t, "13.9")
	a.remind(t)
	a.daysPass(t, "0.1")
	a.remind(t, stillWaiting)
	a.expectRepresentative(t, farhan, aliAsSon) // the draft still waits

	a.remind(t)
	a.daysPass(t, "30")
	a.remind(t)
}

// AC-3
func TestANewLinkStartsANewPeriod(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	a.link(t, farhan)
	a.daysPass(t, "10")
	a.link(t, farhan)

	a.daysPass(t, "10") // the old link is 20 days old, but it was replaced
	a.remind(t)
	a.daysPass(t, "4")
	a.remind(t, stillWaiting)

	a.link(t, farhan)
	a.remind(t)
	a.daysPass(t, "14")
	a.remind(t, stillWaiting)
}

// AC-2, AC-4
func TestTheReminderAlsoWaitsForTheSelfie(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		selfie string
		want   []string
	}{
		"without a selfie": {"NULL", []string{stillWaiting}},
		"with a selfie":    {"gen_random_uuid()", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali, _, _ := a.aliAndFarhan(t)
			// Someone who joined later has nothing to do with the consent.
			url, link := a.invite(t, ali, "assistant")
			a.helps(t, "mother@example.com", link)
			expect(t, a.send("POST", url+"/confirm", ali, ""), http.StatusNoContent, "")
			a.exec(t, "INSERT INTO identity_files (candidate_id, selfie_file) SELECT id, "+c.selfie+" FROM candidates")
			a.notices.Expect(t, someoneWaits)

			a.daysPass(t, "14")

			a.remind(t, c.want...)
		})
	}
}

// AC-4
func TestThereIsNoReminderWhenNothingWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	a.link(t, farhan)
	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "") // cancelled
	expect(t, a.send("POST", draftURL, farhan, draft(nil)), http.StatusCreated, "")
	expect(t, a.send("POST", declineURL, "", only(a.link(t, farhan))), http.StatusNoContent, "") // refused

	a.daysPass(t, "14")
	a.remind(t)
}

// Ali agreed, and then removed his father before the selfie.
func TestARemovedRepresentativeIsNotReminded(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _, url := a.aliAndFarhan(t)
	expect(t, a.send("DELETE", url, ali, ""), http.StatusNoContent, "")
	a.notices.Expect(t, "farhan@example.com: Your access to a profile has changed.")

	a.daysPass(t, "14")
	a.remind(t)
}

// AC-5
func TestTheNextRunUsesTheChangedNumberOfDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.link(t, a.withDraft(t, "farhan@example.com"))
	a.daysPass(t, "7")
	a.remind(t)

	a.exec(t, "UPDATE settings SET value = '7' WHERE key = 'consent_reminder_days'")
	a.remind(t, stillWaiting)
}

// AC-6: the time is saved first, so a send that fails is not repeated. The job stops
// there, so the others get their reminder when it is tried again.
func TestAFailedSendIsNotRepeatedAndTheOthersAreRemindedLater(t *testing.T) {
	// Not parallel: it reads the log, which every test shares.
	a := newApp(t)
	a.link(t, a.withDraft(t, "bilal@example.com"))
	a.link(t, a.withDraft(t, "farhan@example.com"))
	a.daysPass(t, "14")
	var logs bytes.Buffer
	normal := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(normal) })
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer down.Close()

	broken := notify.Service{Pool: a.pool, Email: notify.Resend{URL: down.URL}}
	err := RemindRepresentatives(broken)(t.Context())
	if err == nil || strings.Contains(err.Error(), "bilal") {
		t.Errorf("expected an error without the email address, got %v", err)
	}

	a.remind(t, stillWaiting) // the oldest link was Bilal's
	if !strings.Contains(logs.String(), "count=1") {
		t.Errorf("expected the number of reminders in the log, got %q", logs.String())
	}
	if strings.Contains(logs.String(), "@example.com") {
		t.Errorf("the log says who was reminded: %q", logs.String())
	}
}

func TestTheJobFailsWhenItCannotReadTheDatabase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "UPDATE settings SET value = '0' WHERE key = 'consent_reminder_days'")
	if err := RemindRepresentatives(a.notifier)(t.Context()); err == nil {
		t.Error("expected an error for a broken setting")
	}
	a.pool.Close()
	if err := RemindRepresentatives(a.notifier)(t.Context()); err == nil {
		t.Error("expected an error without a database")
	}
}
