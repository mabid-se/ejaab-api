package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	reviewsURL = "/api/v1/admin/profile-reviews"

	reviewNotFound = "Review not found."
)

// newReviewAPI is newCheckAPI with Omar, who is a Moderator. It returns the Authorization
// headers of Omar and Bilal.
func newReviewAPI(t *testing.T) (a *api, omar, bilal string) {
	t.Helper()
	a, bilal = newCheckAPI(t)
	a.addAdmins(t, "omar", "moderator")
	return a, "Bearer " + a.logIn(t, "omar@example.com"), bilal
}

// submitProfile makes a candidate who has just sent an identity and a profile. It returns
// the IDs of the identity check and the profile review.
func (a *api) submitProfile(t *testing.T, name string) (check, review string) {
	t.Helper()
	check = a.submitCandidate(t, name)
	return check, a.text(t, `INSERT INTO profile_reviews (candidate_id, kind)
		SELECT candidate_id, 'profile' FROM identity_checks WHERE id = $1 RETURNING id::text`, check)
}

// verify approves an identity directly in the database.
func (a *api) verify(t *testing.T, check string) {
	t.Helper()
	a.exec(t, `UPDATE identity_checks SET status = 'approved', decided_at = now(), number_fingerprint = '\x01',
		decided_by = (SELECT id FROM admin_users WHERE email = 'bilal@example.com') WHERE id = $1`, check)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified' WHERE id = $1", a.candidateOf(t, check))
}

func (a *api) readReviews(t *testing.T, admin, page string) checkPage {
	t.Helper()
	res := a.call("GET", reviewsURL+page, admin)
	var got checkPage
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK || got.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	return got
}

// reviewJSON is one review as the dashboard sees it.
type reviewJSON struct {
	ID, Kind, CandidateID, Version, SelfieURL string
	Photos                                    []struct{ ID, URL string }
	Profile                                   map[string]any
	Flags                                     []struct{ Field, Rule, Text string }
}

func (a *api) readReview(t *testing.T, admin, id string) reviewJSON {
	t.Helper()
	res := a.call("GET", reviewsURL+"/"+id, admin)
	var got reviewJSON
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	return got
}

func TestAProfileWaitsForAModeratorOnlyAfterTheIdentityIsVerified(t *testing.T) {
	t.Parallel()
	a, omar, bilal := newReviewAPI(t)
	check, review := a.submitProfile(t, "Hafsa")

	if got := a.readReviews(t, omar, ""); len(got.Data) != 0 || got.Meta.Total != 0 {
		t.Errorf("expected an empty queue, got %+v", got)
	}
	expectError(t, a.call("GET", reviewsURL+"/"+review, omar), http.StatusNotFound, "", reviewNotFound)

	expectJSON(t, a.approve(check, bilal, goodApproval), http.StatusNoContent, "")

	if got := a.readReviews(t, omar, ""); got.names() != "Hafsa Khan" || got.Meta.Total != 1 {
		t.Errorf("expected Hafsa, got %+v", got)
	}
}

func TestTheOldestProfileIsFirst(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	for name, sent := range map[string]string{"Hafsa": "2026-12-02", "Ayesha": "2026-12-01", "Maryam": "2026-12-03", "Gone": "2026-11-01", "Left": "2026-11-02", "Decided": "2026-11-03"} {
		check, review := a.submitProfile(t, name)
		a.verify(t, check)
		a.exec(t, "UPDATE profile_reviews SET created_at = $2::text::timestamptz WHERE id = $1", review, sent+"T10:00:00Z")
	}
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE first_name = 'Gone'")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'left@example.com'")
	a.exec(t, "UPDATE profile_reviews SET status = 'approved', decided_at = now(), decided_by = (SELECT id FROM admin_users LIMIT 1) WHERE created_at = '2026-11-03T10:00:00Z'")
	a.exec(t, "UPDATE candidates SET last_name = NULL WHERE first_name = 'Maryam'")

	got := a.readReviews(t, omar, "")

	if got.names() != "Ayesha Khan, Hafsa Khan, Maryam" || got.Meta.Total != 3 || got.Meta.Page != 1 || got.Meta.PageSize != 50 {
		t.Errorf("wrong queue: %+v", got)
	}
	if first := got.Data[0]; first.Kind != "profile" || first.SubmittedAt != "2026-12-01T10:00:00Z" ||
		first.ID != a.text(t, "SELECT id::text FROM profile_reviews WHERE created_at = '2026-12-01T10:00:00Z'") {
		t.Errorf("wrong item: %+v", first)
	}
	if second := a.readReviews(t, omar, "?page=2"); len(second.Data) != 0 || second.Meta.Page != 2 || second.Meta.Total != 3 {
		t.Errorf("expected an empty second page, got %+v", second)
	}
	expectError(t, a.call("GET", reviewsURL+"?page=0", omar), http.StatusBadRequest, "page", "Please enter a page number from 1.")
}

func TestAModeratorSeesEverythingNeededToJudgeAProfile(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	check, review := a.submitProfile(t, "Hafsa")
	a.verify(t, check)
	candidate := a.candidateOf(t, check)
	a.exec(t, `UPDATE candidates SET phone_number = '+923001234567', phone_visibility = 'private', sect = 'sunni',
		about_me = 'I am kind', looking_for = 'Looking for a fair girl, Rajput family only' WHERE id = $1`, candidate)
	a.exec(t, `INSERT INTO photos (id, candidate_id, position, removed_at, visibility) VALUES
		(gen_random_uuid(), $1, 1, now(), NULL), (gen_random_uuid(), $1, 3, NULL, 'only_me'), (gen_random_uuid(), $1, 2, NULL, NULL)`, candidate)
	// Every picture is a text here, so the test can see which one a link opens.
	if err := a.idImages.SaveJPEG(t.Context(), a.text(t, "SELECT selfie_file::text FROM identity_checks"), []byte("the selfie")); err != nil {
		t.Fatal(err)
	}
	for _, position := range []string{"2", "3"} {
		id := a.text(t, "SELECT id::text FROM photos WHERE position = $1::text::integer", position)
		if err := a.photos.SaveJPEG(t.Context(), id, []byte("photo "+position)); err != nil {
			t.Fatal(err)
		}
	}
	// A later selfie that no officer has approved must not be shown.
	a.exec(t, `INSERT INTO identity_checks (candidate_id, first_name, gender, date_of_birth, document_type, document_country, front_file, back_file, selfie_file)
		SELECT candidate_id, first_name, gender, date_of_birth, document_type, document_country, front_file, back_file, gen_random_uuid()
		FROM identity_checks`)

	got := a.readReview(t, omar, review)

	if got.ID != review || got.Kind != "profile" || got.CandidateID != candidate || got.Version == "" {
		t.Errorf("wrong review: %+v", got)
	}
	opens := func(link string) string {
		picture, err := http.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		defer picture.Body.Close()
		content, _ := io.ReadAll(picture.Body)
		return string(content)
	}
	if len(got.Photos) != 2 || opens(got.Photos[0].URL) != "photo 2" || opens(got.Photos[1].URL) != "photo 3" || opens(got.SelfieURL) != "the selfie" {
		t.Errorf("wrong pictures: %+v, selfie %s", got.Photos, got.SelfieURL)
	}
	if got.Photos[0].ID != a.text(t, "SELECT id::text FROM photos WHERE position = 2") {
		t.Errorf("wrong photo ID %s", got.Photos[0].ID)
	}
	if len(got.Flags) != 2 || got.Flags[0].Field != "lookingFor" || got.Flags[0].Rule != "complexion" || got.Flags[0].Text != "fair girl" ||
		got.Flags[1].Rule != "caste" || got.Flags[1].Text != "Rajput" {
		t.Errorf("wrong flags: %+v", got.Flags)
	}
	religion, _ := got.Profile["religion"].(map[string]any)
	texts, _ := got.Profile["texts"].(map[string]any)
	if len(got.Profile) != 10 || religion["sect"] != "sunni" || texts["aboutMe"] != "I am kind" {
		t.Errorf("expected every section, as in GET /profile, got %v", got.Profile)
	}

	// Exactly the fields of openapi.yaml, and nothing that a moderator may not see.
	body := a.call("GET", reviewsURL+"/"+review, omar).Body.String()
	var all map[string]any
	if err := json.Unmarshal([]byte(body), &all); err != nil {
		t.Fatal(err)
	}
	var fields []string
	for field := range all {
		fields = append(fields, field)
	}
	slices.Sort(fields)
	if got := strings.Join(fields, " "); got != "candidateId edit flags id kind photos profile selfieUrl version" || all["edit"] != nil {
		t.Errorf("wrong fields: %s", got)
	}
	for _, secret := range []string{
		"2000-01-31", "dateOfBirth", "3001234567", "national_id",
		a.text(t, "SELECT front_file::text FROM identity_checks LIMIT 1"), a.text(t, "SELECT back_file::text FROM identity_checks LIMIT 1"),
	} {
		if strings.Contains(body, secret) {
			t.Errorf("a moderator must not see %s", secret)
		}
	}

	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=selfie_viewed")
	if len(log.Data) != 2 { // it was opened twice
		t.Fatalf("expected two views in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "omar@example.com", "selfie_viewed", candidate, "", "")
}

func TestTheVersionChangesWithTheProfile(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	check, review := a.submitProfile(t, "Hafsa")
	a.verify(t, check)
	last := a.readReview(t, omar, review).Version
	if again := a.readReview(t, omar, review).Version; again != last {
		t.Errorf("nothing changed, but the version did: %s and %s", last, again)
	}
	for _, change := range []string{
		"UPDATE candidates SET about_me = 'I am kind'",
		"INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, 1 FROM candidates",
		"INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, 2 FROM candidates",
		"UPDATE photos SET position = 3 - position", // another main photo
		"UPDATE photos SET removed_at = now() WHERE position = 2",
		"INSERT INTO candidate_languages (candidate_id, option_id, level) SELECT candidates.id, options.id, 'fluent' FROM candidates, options WHERE list = 'language' LIMIT 1",
		"UPDATE identity_checks SET selfie_file = gen_random_uuid()",
	} {
		a.exec(t, change)
		now := a.readReview(t, omar, review).Version
		if now == last {
			t.Errorf("the version stayed the same after: %s", change)
		}
		last = now
	}
}

func TestAModeratorSeesNothingWhenTheViewCannotBeRecorded(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	check, review := a.submitProfile(t, "Hafsa")
	a.verify(t, check)
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away")

	expectError(t, a.call("GET", reviewsURL+"/"+review, omar), http.StatusInternalServerError, "", somethingWrong)
}

func TestAnUnknownDecidedOrDeletedReviewIsNotFound(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	ids := []string{"00000000-0000-4000-8000-000000000000", "hafsa"}
	for _, name := range []string{"Gone", "Left", "Decided"} {
		check, review := a.submitProfile(t, name)
		a.verify(t, check)
		ids = append(ids, review)
	}
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE first_name = 'Gone'")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'left@example.com'")
	a.exec(t, "UPDATE profile_reviews SET status = 'rejected', reject_reasons = '{photo_not_you}', decided_at = now(), decided_by = (SELECT id FROM admin_users LIMIT 1) WHERE id = $1", ids[4])

	for _, id := range ids {
		expectError(t, a.call("GET", reviewsURL+"/"+id, omar), http.StatusNotFound, "", reviewNotFound)
	}
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("expected nothing in the audit log, got %d", n)
	}
}

func TestWithoutFileStorageAReviewCannotBeOpened(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "bilal", "verification_officer")
	check, review := a.submitProfile(t, "Hafsa")
	a.verify(t, check)

	expectError(t, a.call("GET", reviewsURL+"/"+review, "Bearer "+a.logIn(t, "sana@example.com")), http.StatusServiceUnavailable, "", notAvailable)
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Error("nothing was shown, so it must not be in the audit log")
	}
}

func TestOnlyModeratorsAndAdminsCanReviewAProfile(t *testing.T) {
	t.Parallel()
	a, omar, _ := newReviewAPI(t)
	check, review := a.submitProfile(t, "Hafsa")
	a.verify(t, check)

	for _, role := range []string{"verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		expectError(t, a.call("GET", reviewsURL, omar), http.StatusForbidden, "", notAllowed)
		expectError(t, a.call("GET", reviewsURL+"/"+review, omar), http.StatusForbidden, "", notAllowed)
	}
	expectError(t, a.call("GET", reviewsURL, ""), http.StatusUnauthorized, "", logInAgain)
	expectError(t, a.call("GET", reviewsURL+"/"+review, ""), http.StatusUnauthorized, "", logInAgain)

	for _, role := range []string{"super_admin", "admin", "senior_moderator", "moderator"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		a.readReviews(t, omar, "")
		a.readReview(t, omar, review)
	}
}
