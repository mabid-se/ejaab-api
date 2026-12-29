package verification

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const checkYourID = "@example.com: Please check your ID document in Ejaab."

// expiresIn sets the last day of every approved document, counted from today in UTC, and
// returns it.
func (a *app) expiresIn(t *testing.T, days int) string {
	t.Helper()
	day := time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly)
	a.exec(t, "UPDATE identity_checks SET expires_on = $1::text::date WHERE status = 'approved'", day)
	return day
}

// runJob does the daily job once and checks who was notified.
func (a *app) runJob(t *testing.T, want ...string) {
	t.Helper()
	if err := checkDocumentExpiry(t.Context(), a.notifier, time.Minute); err != nil {
		t.Errorf("expected the job to work, got %v", err)
	}
	a.notices.Expect(t, want...)
}

// aliIs checks Ali's identity, whether others can find him, and whether he can submit.
func (a *app) aliIs(t *testing.T, token, day, reason, status, inReview, discoverable, canSubmit string) {
	t.Helper()
	if day != "null" {
		day = `"` + day + `"`
	}
	expect(t, a.send("GET", reviewURL, token, ""), http.StatusOK, `{"canSubmit":`+canSubmit+`,"discoverable":`+discoverable+
		`,"identity":{"documentExpiresOn":`+day+`,"final":false,"inReview":`+inReview+`,"reason":`+reason+`,"status":"`+status+
		`"},"identityChange":null,`+approvedProfile)
}

// AC-1, AC-7, AC-9
func TestAPersonIsRemindedOnceAndCanSendANewDocument(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	day := a.expiresIn(t, 31)
	a.runJob(t)
	a.aliIs(t, ali, day, "null", "verified", "false", "true", "false")
	expect(t, a.send("PUT", imagesURL+"front", ali, testr2.Picture(t, 600, 400)), http.StatusConflict, isVerified)
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)

	day = a.expiresIn(t, 30)
	a.runJob(t, "ali"+checkYourID)
	a.runJob(t)
	a.aliIs(t, ali, day, "null", "verified", "false", "true", "false")

	expectMissing(t, a.send("POST", submitURL, ali, ""), "front") // the old image is not enough
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.aliIs(t, ali, day, "null", "verified", "false", "true", "true")
	a.submit(t, ali)
	a.aliIs(t, ali, day, "null", "verified", "true", "true", "false")
	if n := len(a.r2.Files()); n != 4 {
		t.Errorf("expected the 3 approved images and the new one, got %d files", n)
	}
}

func TestTheNextRunUsesTheChangedNumberOfDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.verifiedAli(t)
	a.expiresIn(t, 30)
	a.exec(t, "UPDATE settings SET value = '7' WHERE key = 'document_reminder_days'")
	a.runJob(t)
	a.expiresIn(t, 7)
	a.runJob(t, "ali"+checkYourID)
}

// AC-2, AC-9
func TestAnExpiredDocumentHidesTheProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	day := a.expiresIn(t, 0) // still valid today
	a.runJob(t, "ali"+checkYourID)
	a.aliIs(t, ali, day, "null", "verified", "false", "true", "false")

	day = a.expiresIn(t, -1)
	a.runJob(t, "ali"+checkYourID)
	a.runJob(t)

	a.aliIs(t, ali, day, "null", "expired", "false", "false", "false")
	a.expectStopped(t, ali, verifyFirst)
	expectMissing(t, a.send("POST", submitURL, ali, ""), "front")
	a.save(t, documentURL, ali, passport)
	expectMissing(t, a.send("POST", submitURL, ali, ""), "front")
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)
	a.aliIs(t, ali, day, "null", "expired", "true", "false", "false")
	a.runJob(t)
}

// AC-3, AC-5
func TestANewDocumentThatWaitsKeepsThePersonVerified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.expiresIn(t, 5)
	a.runJob(t, "ali"+checkYourID)
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)

	day := a.expiresIn(t, -1)
	a.runJob(t)
	a.aliIs(t, ali, day, "null", "verified", "true", "true", "false")

	a.reject(t, "document_unclear", "expired") // as the admin endpoint does
	a.aliIs(t, ali, day, `"document_unclear"`, "expired", "false", "false", "true")
	a.submit(t, ali)
	a.aliIs(t, ali, day, "null", "expired", "true", "false", "false")
}

// AC-5
func TestARejectedDocumentCanBeSentAgainBeforeTheOldOneExpires(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	day := a.expiresIn(t, 5)
	a.runJob(t, "ali"+checkYourID)
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)
	a.reject(t, "document_unclear", "verified")

	a.aliIs(t, ali, day, `"document_unclear"`, "verified", "false", "true", "true")
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 700, 400))
	a.submit(t, ali)
	a.runJob(t)
}

// A changed name with the same document is not a new document.
func TestAChangedNameThatWaitsDoesNotKeepAnExpiredDocumentAlive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.surname(t, ali, "Raza")
	a.submit(t, ali)
	a.expiresIn(t, 5)
	a.runJob(t) // he can't send anything now, so he is reminded after the decision

	a.expiresIn(t, -1)
	a.runJob(t, "ali"+checkYourID)
	if got := a.query(t, "SELECT verification_status FROM candidates"); got != "expired" {
		t.Errorf("expected expired, got %s", got)
	}
}

func TestAChangedNameNeedsTheNewDocumentAfterTheReminder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.expiresIn(t, 5)
	a.runJob(t, "ali"+checkYourID)
	a.surname(t, ali, "Raza")
	expectMissing(t, a.send("POST", submitURL, ali, ""), "front")
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)
}

// The document may still be valid for weeks, so it can't stop the review of a profile.
func TestARejectedProfileIsSentWithoutANewDocument(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.expiresIn(t, 5)
	a.runJob(t, "ali"+checkYourID)
	a.exec(t, "UPDATE candidates SET approval_status = 'rejected'")

	a.submit(t, ali)

	if got := a.query(t, `SELECT concat_ws(' ', verification_status, approval_status,
		(SELECT count(*) FROM identity_checks WHERE status = 'pending')) FROM candidates`); got != "verified pending 0" {
		t.Errorf("expected only the profile review, got %s", got)
	}
}

// AC-6
func TestADocumentWithoutAnExpiryDateStaysValid(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.runJob(t)
	a.aliIs(t, ali, "null", "null", "verified", "false", "true", "false")
	expect(t, a.send("PUT", documentURL, ali, passport), http.StatusConflict, isVerified)
}

func TestOnlyTheNewestDocumentCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.expiresIn(t, -1)
	a.exec(t, `INSERT INTO identity_checks (candidate_id, status, first_name, gender, date_of_birth, document_type,
			document_country, front_file, selfie_file, created_at, decided_by, decided_at, number_fingerprint, expires_on)
		SELECT candidate_id, 'approved', first_name, gender, date_of_birth, 'passport', 'PK', gen_random_uuid(),
			gen_random_uuid(), created_at + interval '1 day', decided_by, decided_at, number_fingerprint, '2099-12-31' FROM identity_checks`)
	a.runJob(t)
	a.aliIs(t, ali, "2099-12-31", "null", "verified", "false", "true", "false")
}

func TestNobodyIsNotifiedAfterAFinalRejectionOrWithoutAnAccount(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"rejected for good": "UPDATE candidates SET verification_status = 'rejected'",
		"deleted account":   "UPDATE accounts SET deleted_at = now()",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.verifiedAli(t)
			a.exec(t, change)
			a.expiresIn(t, 5)
			a.runJob(t)
			a.expiresIn(t, -1)
			a.runJob(t)
			if n := a.query(t, "SELECT count(*)::text FROM candidates WHERE verification_status = 'expired'"); n != "0" {
				t.Error("expected no new status")
			}
		})
	}
}

// AC-8
func TestTheDocumentOfARepresentativeExpiresOnItsOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.submittedFarhan(t)
	a.fillIn(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	a.sendID(t, ali, ali)
	a.submit(t, ali)
	a.approveAli(t)
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	day := a.expiresIn(t, 5)
	a.exec(t, "UPDATE identity_checks SET expires_on = NULL WHERE candidate_id IS NOT NULL")
	own := func(canSubmit, inReview, status string) {
		t.Helper()
		a.expectOwnIdentity(t, farhan, strings.Replace(ownIdentity(canSubmit, "false", inReview, "null", status),
			`"documentExpiresOn":null`, `"documentExpiresOn":"`+day+`"`, 1))
	}
	own("false", "false", "verified")
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusConflict, nothingToSend)

	a.runJob(t, "farhan"+checkYourID)
	expectMissing(t, a.send("POST", ownSubmitURL, farhan, ""), "front")
	a.exec(t, "UPDATE identity_checks SET expires_on = expires_on - 6")
	day = time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	a.runJob(t, "farhan"+checkYourID)
	own("false", "false", "expired")
	a.aliIs(t, ali, "null", "null", "verified", "false", "true", "false")

	a.save(t, ownImagesURL+"front", farhan, testr2.Picture(t, 600, 400))
	own("true", "false", "expired")
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")
	own("false", "true", "expired")
}

// AC-9: everyone is expired at once, and what could not be sent in time comes the next day.
func TestTheJobStopsInTimeAndTheRestIsSentLater(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.verifiedAli(t)
	a.expiresIn(t, -1)
	if err := checkDocumentExpiry(t.Context(), a.notifier, 0); err != nil {
		t.Error(err)
	}
	a.notices.Expect(t)
	if got := a.query(t, "SELECT verification_status FROM candidates"); got != "expired" {
		t.Errorf("expected expired, got %s", got)
	}
	a.runJob(t, "ali"+checkYourID)
}

// AC-9: the time is saved first, so a send that fails is not repeated.
func TestAFailedSendIsNotRepeatedAndTheLogNamesNobody(t *testing.T) {
	// Not parallel: it reads the log, which every test shares.
	a := newApp(t)
	a.verifiedAli(t)
	a.expiresIn(t, -1)
	var logs bytes.Buffer
	normal := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(normal) })
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer down.Close()

	broken := notify.Service{Pool: a.pool, Email: notify.Resend{URL: down.URL}}
	if err := checkDocumentExpiry(t.Context(), broken, time.Minute); err == nil || strings.Contains(err.Error(), "ali") {
		t.Errorf("expected an error without the email address, got %v", err)
	}
	a.runJob(t)
	if !strings.Contains(logs.String(), "expired=1 reminded=0") || strings.Contains(logs.String(), "@example.com") {
		t.Errorf("wrong log: %q", logs.String())
	}
}

// Without a lock, the job would overwrite the approval of a new document.
func TestTheJobWaitsForADecision(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.verifiedAli(t)
	a.expiresIn(t, -1)
	deciding, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer deciding.Rollback(t.Context())
	for _, sql := range []string{
		"UPDATE candidates SET verification_status = 'verified'",
		"UPDATE identity_checks SET expires_on = '2099-12-31'",
	} {
		if _, err := deciding.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() { done <- checkDocumentExpiry(t.Context(), a.notifier, time.Minute) }()
	for a.query(t, `SELECT count(*)::text FROM pg_locks AS waiting
		JOIN pg_locks AS mine ON mine.pid = waiting.pid AND mine.relation = 'candidates'::regclass WHERE NOT waiting.granted`) == "0" {
		select {
		case err := <-done:
			t.Fatalf("the job did not wait: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err := deciding.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	if got := a.query(t, "SELECT verification_status FROM candidates"); got != "verified" {
		t.Errorf("expected verified, got %s", got)
	}
	a.notices.Expect(t)
}

func TestTheExpiryJobFailsWhenItCannotReadTheDatabase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "UPDATE settings SET value = '0' WHERE key = 'document_reminder_days'")
	if err := checkDocumentExpiry(t.Context(), a.notifier, time.Minute); err == nil {
		t.Error("expected an error for a broken setting")
	}
	a.pool.Close()
	if err := checkDocumentExpiry(t.Context(), a.notifier, time.Minute); err == nil {
		t.Error("expected an error without a database")
	}
}
