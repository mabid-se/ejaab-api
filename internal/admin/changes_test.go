package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// changeDetails makes a verified candidate who has sent another surname, gender and date of
// birth, with the same ID card. It returns the ID of the new check.
func (a *api) changeDetails(t *testing.T, name string) string {
	t.Helper()
	first := a.submitCandidate(t, name)
	a.verify(t, first)
	candidate := a.candidateOf(t, first)
	a.exec(t, `UPDATE candidates SET approval_status = 'approved', hijab = 'niqab' WHERE id = $1`, candidate)
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values) VALUES
		($1, 'beard', 'preferred', '{full}'), ($1, 'sect', 'preferred', '{sunni}')`, candidate)
	a.exec(t, `INSERT INTO identity_changes (candidate_id, first_name, last_name, gender, date_of_birth)
		VALUES ($1, $2, 'Malik', 'male', '2000-02-01')`, candidate, name)
	return a.text(t, `INSERT INTO identity_checks (candidate_id, first_name, last_name, gender, date_of_birth, document_type,
			document_country, front_file, back_file, selfie_file, created_at)
		SELECT candidate_id, first_name, 'Malik', 'male', '2000-02-01', document_type, document_country, gen_random_uuid(),
			gen_random_uuid(), selfie_file, created_at + interval '1 second' FROM identity_checks WHERE id = $1 RETURNING id::text`, first)
}

// live is what others see of the only candidate, and whether a change waits.
func (a *api) live(t *testing.T) string {
	t.Helper()
	return a.text(t, `SELECT concat_ws(' ', last_name, gender, date_of_birth, hijab, verification_status,
			(SELECT string_agg(field, ',' ORDER BY field) FROM preferences),
			(SELECT 'waits' FROM identity_changes)) FROM candidates`)
}

const (
	before = "Khan female 2000-01-31 niqab verified beard,sect waits"
	after  = "Malik male 2000-02-01 verified sect" // only a woman can prefer a beard
)

func TestAnOfficerSeesTheOldAndNewDetailsOfAChange(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.changeDetails(t, "Hafsa")
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 1 || got.Data[0].Kind != "change" || got.Data[0].Name != "Hafsa Malik" {
		t.Errorf("wrong queue: %+v", got)
	}

	res := a.call("GET", checksURL+"/"+check, bilal)
	var got struct {
		Kind, LastName, Gender, DateOfBirth string
		Current                             map[string]any
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	current, _ := json.Marshal(got.Current)
	if got.Kind != "change" || got.LastName != "Malik" || got.Gender != "male" || got.DateOfBirth != "2000-02-01" ||
		string(current) != `{"dateOfBirth":"2000-01-31","firstName":"Hafsa","gender":"female","lastName":"Khan"}` {
		t.Errorf("wrong check: %s", res.Body)
	}
}

func TestAnApprovedChangeGoesLive(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.changeDetails(t, "Hafsa")
	// The images of both checks. The selfie is the same one.
	for _, file := range strings.Fields(a.text(t, `SELECT string_agg(DISTINCT file::text, ' ')
		FROM identity_checks, unnest(ARRAY[front_file, back_file, selfie_file]) AS file`)) {
		if err := a.idImages.SaveJPEG(t.Context(), file, []byte("a picture")); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.live(t); got != before {
		t.Fatalf("expected the old details, got %s", got)
	}

	expectJSON(t, a.approve(check, bilal, goodApproval), http.StatusNoContent, "")

	if got := a.live(t); got != after {
		t.Errorf("expected %s, got %s", after, got)
	}
	a.notices.Expect(t, "hafsa"+reviewNews)
	// Only the images of the new check are left.
	left := a.text(t, "SELECT concat_ws(' ', front_file, back_file, selfie_file) FROM identity_checks WHERE id = $1", check)
	if files := a.idFiles.Files(); len(files) != 3 {
		t.Errorf("expected 3 files, got %d", len(files))
	} else {
		for _, file := range strings.Fields(left) {
			if files[file] == "" {
				t.Errorf("the file %s is gone", file)
			}
		}
	}
}

func TestARejectedChangeKeepsTheOldDetails(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.changeDetails(t, "Hafsa")

	expectJSON(t, a.reject(check, bilal, "details_mismatch"), http.StatusNoContent, "")

	a.expectStatus(t, check, "rejected verified")
	if got := a.live(t); got != before {
		t.Errorf("expected no change, got %s", got)
	}
	a.notices.Expect(t, "hafsa"+reviewNews)
}

func TestAChangeRejectedForGoodRejectsThePerson(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.changeDetails(t, "Hafsa")

	expectJSON(t, a.reject(check, bilal, "under_18"), http.StatusNoContent, "")

	if got := a.live(t); got != "Khan female 2000-01-31 niqab rejected beard,sect" {
		t.Errorf("expected the old details and rejected, got %s", got)
	}
}

func TestARepresentativesChangedNameGoesLiveAfterApproval(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	first := a.submitRepresentative(t, "Farhan", "")
	expectJSON(t, a.approve(first, bilal, goodApproval), http.StatusNoContent, "")
	send := func() string {
		return a.text(t, `INSERT INTO identity_checks (representative_id, first_name, document_type, document_country, front_file, selfie_file, created_at)
			SELECT account_id, 'Farhan', 'passport', 'PK', gen_random_uuid(), gen_random_uuid(), clock_timestamp() FROM representatives RETURNING id::text`)
	}
	a.exec(t, "INSERT INTO identity_changes (representative_id, first_name) SELECT account_id, 'Farhan' FROM representatives")
	const name = `SELECT concat_ws(' ', first_name, last_name, verification_status) FROM representatives`

	check := send()
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 1 || got.Data[0].Kind != "change" {
		t.Errorf("wrong queue: %+v", got)
	}
	if res := a.call("GET", checksURL+"/"+check, bilal); !strings.Contains(res.Body.String(),
		`"current":{"dateOfBirth":null,"firstName":"Farhan","gender":null,"lastName":"Ahmed"}`) {
		t.Errorf("wrong current details: %s", res.Body)
	}
	expectJSON(t, a.reject(check, bilal, "document_unclear"), http.StatusNoContent, "")
	if got := a.text(t, name); got != "Farhan Ahmed verified" {
		t.Errorf("expected the old name, got %s", got)
	}

	expectJSON(t, a.approve(send(), bilal, goodApproval), http.StatusNoContent, "")
	if got := a.text(t, name); got != "Farhan verified" { // the new name has no surname
		t.Errorf("expected the new name, got %s", got)
	}
	if n := a.count(t, "SELECT count(*) FROM identity_changes"); n != 0 {
		t.Error("the change still waits")
	}
}

// askMainPhoto makes a live profile with three photos, of which the last waits to be the
// main one. It returns the ID of the review.
func (a *api) askMainPhoto(t *testing.T, name string) string {
	t.Helper()
	a.exec(t, `UPDATE profile_reviews SET status = 'approved', decided_at = now(), decided_by = (SELECT id FROM admin_users LIMIT 1)
		WHERE id = $1`, a.completeProfile(t, name))
	a.exec(t, "UPDATE candidates SET approval_status = 'approved' WHERE first_name = $1", name)
	a.exec(t, `INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, n
		FROM candidates, generate_series(2, 3) AS n WHERE first_name = $1`, name)
	return a.text(t, `INSERT INTO profile_reviews (candidate_id, kind, photo_id) SELECT candidate_id, 'main_photo', photos.id
		FROM photos JOIN candidates ON candidates.id = candidate_id WHERE position = 3 AND first_name = $1 RETURNING id::text`, name)
}

// album lists the photos of the only candidate in their order. The one that waits is "new".
func (a *api) album(t *testing.T, waiting string) string {
	t.Helper()
	return a.text(t, `SELECT string_agg(CASE WHEN id = $1::text::uuid THEN 'new' ELSE 'old' END, ' ' ORDER BY position)
		FROM photos WHERE removed_at IS NULL`, waiting)
}

func TestAModeratorComparesANewMainPhotoWithTheSelfie(t *testing.T) {
	t.Parallel()
	a, omar, bilal := newReviewAPI(t)
	review := a.askMainPhoto(t, "Hafsa")
	photo := a.text(t, "SELECT photo_id::text FROM profile_reviews WHERE id = $1", review)
	if got := a.readReviews(t, omar, ""); len(got.Data) != 1 || got.Data[0].Kind != "main_photo" || got.Meta.Total != 1 {
		t.Errorf("wrong queue: %+v", got)
	}

	res := a.call("GET", reviewsURL+"/"+review, omar)
	seen := a.readReview(t, omar, review)
	if seen.Kind != "main_photo" || len(seen.Photos) != 1 || seen.Photos[0].ID != photo || seen.SelfieURL == "" ||
		!strings.Contains(res.Body.String(), `"profile":null`) || !strings.Contains(res.Body.String(), `"flags":[]`) {
		t.Errorf("wrong review: %s", res.Body)
	}
	expectError(t, a.approveProfile(review, bilal, seen.Version), http.StatusForbidden, "", "You do not have permission to do this.")

	expectError(t, a.approveProfile(review, omar, "wrong"), http.StatusConflict, "", profileChanged)
	if got := a.album(t, photo); got != "old old new" {
		t.Errorf("the order changed before the approval: %s", got)
	}
	expectJSON(t, a.approveProfile(review, omar, seen.Version), http.StatusNoContent, "")
	if got := a.album(t, photo); got != "new old old" {
		t.Errorf("expected the new photo first, got %s", got)
	}
	a.expectReviewStatus(t, review, "approved approved discoverable")
	a.notices.Expect(t, "hafsa"+reviewNews)
	expectError(t, a.rejectProfile(review, omar, `{"reasons":["photo_not_you"]}`), http.StatusConflict, "", alreadyDecided)
	if n := a.count(t, "SELECT count(*) FROM audit_log WHERE action = 'profile_approved'"); n != 1 {
		t.Errorf("expected one approval in the audit log, got %d", n)
	}
}

func TestARejectedMainPhotoStaysInTheAlbumUnlessItIsNotAllowed(t *testing.T) {
	t.Parallel()
	for reason, want := range map[string]string{"photo_not_you": "old old new", "photo_not_allowed": "old old"} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()
			a, omar, _ := newReviewAPI(t)
			review := a.askMainPhoto(t, "Hafsa")
			photo := a.text(t, "SELECT photo_id::text FROM profile_reviews WHERE id = $1", review)

			expectJSON(t, a.rejectProfile(review, omar, `{"reasons":["`+reason+`"]}`), http.StatusNoContent, "")

			if got := a.album(t, photo); got != want {
				t.Errorf("expected %s, got %s", want, got)
			}
			a.expectReviewStatus(t, review, "rejected approved discoverable") // the profile stays live
			a.notices.Expect(t, "hafsa"+reviewNews)
		})
	}
}

func TestAMainPhotoCanBeJudgedAfterTheIDExpired(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	review := a.askMainPhoto(t, "Hafsa")
	a.exec(t, "UPDATE candidates SET verification_status = 'expired'")
	if got := a.readReviews(t, omar, ""); len(got.Data) != 1 || got.Meta.Total != 1 {
		t.Errorf("expected the photo in the queue, got %+v", got)
	}
	expectJSON(t, a.approveProfile(review, omar, a.readReview(t, omar, review).Version), http.StatusNoContent, "")
}

// Saving a profile locks the candidate and then writes the change. A decision must use the
// same order, or the two would wait for each other and Postgres would stop one of them.
func TestADecisionWaitsForACandidateWhoIsSaving(t *testing.T) {
	t.Parallel()
	for name, decide := range map[string]func(a *api, check, bilal string) int{
		"approve": func(a *api, check, bilal string) int { return a.approve(check, bilal, goodApproval).Code },
		"reject":  func(a *api, check, bilal string) int { return a.reject(check, bilal, "under_18").Code },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, bilal := newCheckAPI(t)
			check := a.changeDetails(t, "Hafsa")
			saving, err := a.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer saving.Rollback(t.Context())
			if _, err := saving.Exec(t.Context(), "SELECT id FROM candidates FOR UPDATE"); err != nil {
				t.Fatal(err)
			}
			decided := make(chan int, 1)
			go func() { decided <- decide(a, check, bilal) }()
			for a.count(t, `SELECT count(*) FROM pg_locks AS waiting
				JOIN pg_locks AS mine ON mine.pid = waiting.pid AND mine.relation = 'candidates'::regclass WHERE NOT waiting.granted`) == 0 {
				select {
				case code := <-decided:
					t.Fatalf("the decision did not wait: %d", code)
				case <-time.After(20 * time.Millisecond):
				}
			}

			if _, err := saving.Exec(t.Context(), "UPDATE identity_changes SET last_name = 'Late'"); err != nil {
				t.Errorf("the candidate could not save: %v", err)
			}
			if err := saving.Rollback(t.Context()); err != nil {
				t.Error(err)
			}
			if code := <-decided; code != http.StatusNoContent {
				t.Errorf("expected 204, got %d", code)
			}
		})
	}
}
