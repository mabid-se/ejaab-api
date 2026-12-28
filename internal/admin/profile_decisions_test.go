package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	reviewNews     = "@example.com: There is news about your Ejaab review."
	profileChanged = "This profile has changed. Please look at it again."
)

// completeProfile makes a verified candidate with every answer that is needed, whose
// profile waits. It returns the ID of the review.
func (a *api) completeProfile(t *testing.T, name string) string {
	t.Helper()
	check, review := a.submitProfile(t, name)
	a.verify(t, check)
	candidate := a.candidateOf(t, check)
	a.exec(t, `UPDATE candidates SET nationalities = '{PK}', country = 'PK', marital_status = 'never_married', sect = 'sunni',
		city_id = (SELECT id FROM options WHERE list = 'city' AND name = 'Lahore') WHERE id = $1`, candidate)
	a.exec(t, "INSERT INTO photos (id, candidate_id, position) VALUES (gen_random_uuid(), $1, 1)", candidate)
	return review
}

func (a *api) approveProfile(id, admin, version string) *httptest.ResponseRecorder {
	return a.send("POST", reviewsURL+"/"+id+"/approve", admin, `{"version":"`+version+`"}`)
}

func (a *api) rejectProfile(id, admin, body string) *httptest.ResponseRecorder {
	return a.send("POST", reviewsURL+"/"+id+"/reject", admin, body)
}

// expectReviewStatus checks the status of a review and of its candidate, such as
// "approved approved discoverable".
func (a *api) expectReviewStatus(t *testing.T, review, want string) {
	t.Helper()
	if got := a.text(t, `SELECT concat_ws(' ', reviews.status, approval_status, CASE WHEN found.id IS NOT NULL THEN 'discoverable' END)
		FROM profile_reviews AS reviews JOIN candidates ON candidates.id = candidate_id
		LEFT JOIN discoverable_candidates AS found ON found.id = candidates.id WHERE reviews.id = $1`, review); got != want {
		t.Errorf("expected %s, got %s", want, got)
	}
}

func TestAnApprovedProfileBecomesDiscoverable(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Hafsa")
	a.expectReviewStatus(t, review, "pending pending")

	expectJSON(t, a.approveProfile(review, omar, a.readReview(t, omar, review).Version), http.StatusNoContent, "")

	a.expectReviewStatus(t, review, "approved approved discoverable")
	a.notices.Expect(t, "hafsa"+reviewNews)
	if got := a.readReviews(t, omar, ""); len(got.Data) != 0 {
		t.Errorf("expected an empty queue, got %+v", got)
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=profile_approved")
	if len(log.Data) != 1 {
		t.Fatalf("expected one approval in the audit log, got %+v", log.Data)
	}
	candidate := a.text(t, "SELECT candidate_id::text FROM profile_reviews")
	expectEntry(t, log.Data[0], "omar@example.com", "profile_approved", candidate, "", "")
}

func TestARejectedProfileKeepsTheReasonsAndTheNote(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Ali")

	expectJSON(t, a.rejectProfile(review, omar,
		`{"reasons":["text_caste_or_complexion","photo_not_you","text_caste_or_complexion"],"note":"  Please remove \"fair girl\".\nThank you.\u0000 "}`),
		http.StatusNoContent, "")

	a.expectReviewStatus(t, review, "rejected rejected")
	a.notices.Expect(t, "ali"+reviewNews)
	if got := a.text(t, `SELECT concat_ws('|', reject_reasons, note, email, decided_at > now() - interval '1 minute')
		FROM profile_reviews JOIN admin_users ON admin_users.id = decided_by`); got != "{text_caste_or_complexion,photo_not_you}|Please remove \"fair girl\".\nThank you.|omar@example.com|t" {
		t.Errorf("wrong decision: %s", got)
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=profile_rejected")
	if len(log.Data) != 1 {
		t.Fatalf("expected one rejection in the audit log, got %+v", log.Data)
	}
	// The reasons and the note are not in the log.
	expectEntry(t, log.Data[0], "omar@example.com", "profile_rejected", a.text(t, "SELECT candidate_id::text FROM profile_reviews"), "", "")
}

func TestABadRejectionIsRefused(t *testing.T) {
	t.Parallel()
	const chooseReason = "Please choose at least one reason."
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Ali")

	for body, want := range map[string][2]string{
		`{}`:                                   {"reasons", chooseReason},
		`{"reasons":[]}`:                       {"reasons", chooseReason},
		`{"reasons":["photo_not_you","ugly"]}`: {"reasons", chooseReason},
		`{"reasons":["other"]}`:                {"note", "Please write what is wrong."},
		`{"reasons":["photo_not_you","other"],"note":"  "}`:                       {"note", "Please write what is wrong."},
		`{"reasons":["photo_not_you"],"note":"` + strings.Repeat("ا", 501) + `"}`: {"note", "Please use up to 500 characters."},
	} {
		expectError(t, a.rejectProfile(review, omar, body), http.StatusBadRequest, want[0], want[1])
	}
	a.expectReviewStatus(t, review, "pending pending")

	expectJSON(t, a.rejectProfile(review, omar, `{"reasons":["other"],"note":"`+strings.Repeat("ا", 500)+`"}`), http.StatusNoContent, "")
	expectJSON(t, a.rejectProfile(a.completeProfile(t, "Omar2"), omar, `{"reasons":["photo_not_you"],"note":null}`), http.StatusNoContent, "")
}

func TestAProfileThatChangedMeanwhileIsNotApproved(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Ali")
	seen := a.readReview(t, omar, review).Version
	a.exec(t, "UPDATE photos SET id = gen_random_uuid()") // another photo

	expectError(t, a.approveProfile(review, omar, seen), http.StatusConflict, "", profileChanged)
	expectError(t, a.approveProfile(review, omar, ""), http.StatusConflict, "", profileChanged)
	a.expectReviewStatus(t, review, "pending pending")

	expectJSON(t, a.approveProfile(review, omar, a.readReview(t, omar, review).Version), http.StatusNoContent, "")
}

// Someone can empty an answer while their profile waits. A live profile must be complete.
func TestAProfileWithSomethingMissingIsNotApproved(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Ali")
	a.exec(t, "UPDATE candidates SET sect = NULL")

	expectError(t, a.approveProfile(review, omar, a.readReview(t, omar, review).Version), http.StatusConflict, "",
		"This profile is not complete. Please reject it.")
	a.expectReviewStatus(t, review, "pending pending")
}

func TestOnlyTheFirstDecisionAboutAProfileCounts(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Hafsa")
	sana := "Bearer " + a.logIn(t, "sana@example.com")
	version := a.readReview(t, omar, review).Version

	var approved, rejected *httptest.ResponseRecorder
	var group sync.WaitGroup
	group.Go(func() { approved = a.approveProfile(review, omar, version) })
	group.Go(func() { rejected = a.rejectProfile(review, sana, `{"reasons":["photo_not_you"]}`) })
	group.Wait()

	first, second, want := approved, rejected, "approved approved discoverable"
	if rejected.Code == http.StatusNoContent {
		first, second, want = rejected, approved, "rejected rejected"
	}
	expectJSON(t, first, http.StatusNoContent, "")
	expectError(t, second, http.StatusConflict, "", alreadyDecided)
	a.expectReviewStatus(t, review, want)
	expectError(t, a.approveProfile(review, omar, version), http.StatusConflict, "", alreadyDecided)
	if n := a.count(t, "SELECT count(*) FROM audit_log WHERE action LIKE 'profile%'"); n != 1 {
		t.Errorf("expected one decision in the audit log, got %d", n)
	}
	a.notices.Expect(t, "hafsa"+reviewNews)
}

func TestAProfileDecisionThatCannotBeRecordedIsNotSaved(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Hafsa")
	version := a.readReview(t, omar, review).Version
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away")

	expectError(t, a.approveProfile(review, omar, version), http.StatusInternalServerError, "", somethingWrong)
	expectError(t, a.rejectProfile(review, omar, `{"reasons":["photo_not_you"]}`), http.StatusInternalServerError, "", somethingWrong)
	a.expectReviewStatus(t, review, "pending pending")
	a.notices.Expect(t)
}

func TestAReviewThatIsNotInTheQueueCannotBeDecided(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	_, unverified := a.submitProfile(t, "Hafsa")
	gone, left := a.completeProfile(t, "Gone"), a.completeProfile(t, "Left")
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE first_name = 'Gone'")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'left@example.com'")

	for _, id := range []string{unverified, gone, left, "00000000-0000-4000-8000-000000000000", "hafsa"} {
		expectError(t, a.approveProfile(id, omar, "x"), http.StatusNotFound, "", reviewNotFound)
		expectError(t, a.rejectProfile(id, omar, `{"reasons":["photo_not_you"]}`), http.StatusNotFound, "", reviewNotFound)
	}
}

func TestOnlyModeratorsAndAdminsCanDecideAboutAProfile(t *testing.T) {
	t.Parallel()
	const reject = `{"reasons":["photo_not_you"]}`
	a, omar, _ := newReviewAPI(t)
	review := a.completeProfile(t, "Hafsa")

	for _, role := range []string{"verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		expectError(t, a.approveProfile(review, omar, "x"), http.StatusForbidden, "", notAllowed)
		expectError(t, a.rejectProfile(review, omar, reject), http.StatusForbidden, "", notAllowed)
	}
	expectError(t, a.approveProfile(review, "", "x"), http.StatusUnauthorized, "", logInAgain)
	expectError(t, a.rejectProfile(review, "", reject), http.StatusUnauthorized, "", logInAgain)
	a.expectReviewStatus(t, review, "pending pending")

	for _, role := range []string{"super_admin", "admin", "senior_moderator", "moderator"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		expectJSON(t, a.rejectProfile(a.completeProfile(t, role), omar, reject), http.StatusNoContent, "")
	}
}
