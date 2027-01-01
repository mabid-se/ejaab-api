package invitations

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const ninetyDays = 90 * 24 * time.Hour

// expireAt does the job once at this moment.
func (a *app) expireAt(t *testing.T, at time.Time) {
	t.Helper()
	if err := a.runExpiry(t, at); err != nil {
		t.Errorf("expected the job to work, got %v", err)
	}
}

func (a *app) runExpiry(t *testing.T, at time.Time) error {
	t.Helper()
	return ExpireInvitations(a.pool, func() time.Time { return at })(t.Context())
}

// expire lets everything that is pending wait for 90 days, and does the job.
func (a *app) expire(t *testing.T) {
	t.Helper()
	a.expireAt(t, time.Now().Add(ninetyDays))
}

// expired sends an invitation that expires. Afterwards it is 100 days old, so the limit of
// two in 30 days doesn't count it.
func (a *app) expired(t *testing.T, sender, recipientName string) {
	t.Helper()
	id := a.invite(t, sender, recipientName).ID
	a.expire(t)
	if got := a.status(t, id); got != "expired" {
		t.Fatalf("expected the invitation to be expired, got %s", got)
	}
	a.daysPass(t)
}

// daysPass makes all invitations 100 days older.
func (a *app) daysPass(t *testing.T) {
	t.Helper()
	a.exec(t, "UPDATE invitations SET created_at = created_at - interval '100 days'")
}

func (a *app) status(t *testing.T, id string) string {
	t.Helper()
	return a.query(t, "SELECT status FROM invitations WHERE id = $1", id)
}

// AC-1 and AC-8 (AC-INV-004)
func TestAnInvitationWithoutAnAnswerExpiresAfter90Days(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	first := a.invite(t, ali, "Sara").ID
	sentAt := time.Now()
	a.sentOn(t, first, sentAt)
	a.sent.Expect(t, "sara@example.com"+newInvitation)

	a.expireAt(t, sentAt.Add(ninetyDays-time.Second))
	a.expectList(t, receivedURL, sara, "Ali pending")
	a.expireAt(t, sentAt.Add(ninetyDays))
	a.expectList(t, receivedURL, sara)
	a.expectList(t, sentURL, ali, "Sara expired")
	a.sent.Expect(t) // nobody is told
	a.expectFound(t, searchURL, ali, "Sara")
	expect(t, a.answer(sara, first, "accept"), http.StatusConflict, tooLate)
	a.expectHistory(t, ali, "invitation_expired Sara", "invitation_sent Sara by Ali Khan")
	a.expectHistory(t, sara, "invitation_expired Ali", "invitation_received Ali")

	// He invites her once more, and both invitations have her card.
	a.expectCanInvite(t, ali, "Sara", true)
	a.invite(t, ali, "Sara")
	a.expectList(t, sentURL, ali, "Sara pending", "Sara expired")
	a.expectList(t, receivedURL, sara, "Ali pending")
}

// AC-8
func TestAnExpiredInvitationToSomeoneWhoIsNotAvailableHasNoCard(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.invite(t, ali, "Sara")
	a.expire(t)
	a.setVisibility(t, sara, "hidden")
	a.expectList(t, sentURL, ali, "unavailable")
	a.setVisibility(t, sara, "discoverable")
	a.expectList(t, sentURL, ali, "Sara expired")
	a.invite(t, ali, "Sara")
	a.foundMatchWell(t, sara, saysNothing)
	a.expectList(t, sentURL, ali, "closed", "unavailable")
}

// AC-2 (AC-INV-005)
func TestASecondExpiryHidesThePersonAsAfterARejection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Laiba", "female")
	for _, name := range []string{"Sara", "Hafsa", "Laiba"} {
		a.choose(t, ali, name, "shortlist")
		a.invite(t, ali, name)
	}
	a.expire(t)
	a.expectFound(t, searchURL, ali, "Hafsa", "Laiba", "Sara")

	a.reject(t, ali, hafsa, "Hafsa")
	last := a.invite(t, ali, "Sara").ID
	a.expire(t)
	a.expectFound(t, searchURL, ali, "Laiba") // one expired, so nothing changes for Laiba
	a.expectFound(t, shortlistURL, ali, "Laiba")
	a.expectClosed(t, ali, "Sara")
	expect(t, a.inviteID(ali, a.id(t, "Sara")), http.StatusNotFound, notAvailable)
	expect(t, a.answer(ali, last, "withdraw"), http.StatusNotFound, notAvailable)
	// The two of Sara look like the two of Hafsa, who rejected the second.
	a.expectList(t, sentURL, ali, "unavailable", "unavailable", "Laiba expired", "unavailable", "unavailable")
	a.expectFound(t, searchURL, sara, "Ali")
	a.expectCanInvite(t, sara, "Ali", true)
}

// AC-3
func TestAWithdrawnInvitationDoesNotCountAsExpired(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Sara", "female")
	a.answerWell(t, ali, a.invite(t, ali, "Sara").ID, "withdraw")
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali, "Sara")
	a.answerWell(t, ali, a.invite(t, ali, "Sara").ID, "withdraw")
	a.expectFound(t, searchURL, ali, "Sara")
	a.daysPass(t)
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali)
}

// AC-4
func TestAnInvitationFromTheOtherSideStartsTheCountAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.expired(t, ali, "Sara")
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali)

	a.expired(t, sara, "Ali") // hers counts for her, not for him
	a.expectFound(t, searchURL, ali, "Sara")
	a.expectFound(t, searchURL, sara, "Ali")
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali, "Sara")
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali)
	a.expectFound(t, searchURL, sara, "Ali")
}

// AC-4: she invites him after only one of his expired.
func TestAnInvitationFromTheOtherSideAlsoCountsBeforeTheSecondExpiry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.expired(t, ali, "Sara")
	a.answerWell(t, sara, a.invite(t, sara, "Ali").ID, "withdraw")
	a.daysPass(t)
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali, "Sara")
}

// AC-4
func TestAcceptingStartsTheCountAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	a.expired(t, ali, "Sara")
	connection := a.connect(t, ali, sara, "Sara")
	expect(t, a.end(ali, connection), http.StatusNoContent, "")
	a.daysPass(t)
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali, "Sara")
	a.expired(t, ali, "Sara")
	a.expectFound(t, searchURL, ali)
}

// AC-5
func TestAnInvitationIsAcceptedOrExpiresButNotBoth(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Sara", "female")
	for range 8 { // they must overlap, so one try could miss a mistake
		a.expired(t, ali, "Sara")
		id := a.invite(t, ali, "Sara").ID
		var group sync.WaitGroup
		accepted := 0
		group.Go(func() { accepted = a.answer(sara, id, "accept").Code })
		group.Go(func() { a.expire(t) })
		group.Wait()

		want, status := http.StatusOK, "accepted 1 0" // the status, connections and hidden people
		if accepted != http.StatusOK {
			want, status = http.StatusConflict, "expired 0 1"
		}
		got := a.query(t, `SELECT status || ' ' || (SELECT count(*) FROM connections) || ' ' ||
			(SELECT count(*) FROM relationship_events) FROM invitations WHERE id = $1`, id)
		events := a.query(t, "SELECT count(*)::text FROM invitation_events WHERE old_status = 'pending' AND invitation_id = $1", id)
		if accepted != want || got != status || events != "1" {
			t.Fatalf("expected one of the two, got %d, %q and %s events", accepted, got, events)
		}
		a.exec(t, "TRUNCATE invitations, relationship_events CASCADE")
	}
}

// AC-6
func TestAnExpiryJobThatStopsHalfwayDoesNothingTwice(t *testing.T) {
	// Not parallel: it reads the log, which every test shares.
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Sara", "female")
	a.candidate(t, "Hafsa", "female")
	a.expired(t, ali, "Hafsa")
	toSara, toHafsa := a.invite(t, ali, "Sara").ID, a.invite(t, ali, "Hafsa").ID
	var logs bytes.Buffer
	normal := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(normal) })

	// The database refuses the last step of the last invitation, so nothing of it is saved.
	a.exec(t, "ALTER TABLE relationship_events ADD CONSTRAINT broken CHECK (kind <> 'invitations_expired')")
	if err := a.runExpiry(t, time.Now().Add(ninetyDays)); err == nil {
		t.Error("expected an error")
	}
	if got := a.status(t, toSara) + " " + a.status(t, toHafsa); got != "expired pending" {
		t.Errorf("expected only the first to be expired, got %s", got)
	}
	a.exec(t, "ALTER TABLE relationship_events DROP CONSTRAINT broken")
	a.expire(t)
	a.expire(t)

	a.expectFound(t, searchURL, ali, "Sara")
	if got := a.query(t, `SELECT (SELECT count(*) FROM invitation_events WHERE new_status = 'expired') || ' ' ||
		(SELECT count(*) FROM relationship_events)`); got != "3 1" {
		t.Errorf("expected each expiry once and one hidden person, got %s", got)
	}
	if got := strings.Count(logs.String(), "count=1"); got != 2 || !strings.Contains(logs.String(), "count=0") {
		t.Errorf("expected how many expired in the log, got %q", logs.String())
	}
	for _, secret := range []string{toSara, toHafsa, a.id(t, "Ali"), a.id(t, "Hafsa")} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log says whose invitation expired: %q", logs.String())
		}
	}
}

// AC-7
func TestTheNextExpiryUsesTheChangedDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Sara", "female")
	id := a.invite(t, ali, "Sara").ID
	in60Days := time.Now().Add(60 * 24 * time.Hour)
	a.expireAt(t, in60Days)
	if got := a.status(t, id); got != "pending" {
		t.Errorf("expected it to wait, got %s", got)
	}
	a.exec(t, "UPDATE settings SET value = '60' WHERE key = 'invitation_expiry_days'")
	a.expireAt(t, in60Days)
	if got := a.status(t, id); got != "expired" {
		t.Errorf("expected it to be expired, got %s", got)
	}
}

func TestTheExpiryJobFailsWhenItCannotReadTheDatabase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "UPDATE settings SET value = '0' WHERE key = 'invitation_expiry_days'")
	if err := a.runExpiry(t, time.Now()); err == nil || !strings.Contains(err.Error(), "invitation_expiry_days") {
		t.Errorf("expected an error that names the setting, got %v", err)
	}
	a.pool.Close()
	if err := a.runExpiry(t, time.Now()); err == nil {
		t.Error("expected an error without a database")
	}
}
