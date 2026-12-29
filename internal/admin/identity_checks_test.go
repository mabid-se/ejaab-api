package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	checksURL = "/api/v1/admin/identity-checks"

	checkNotFound  = "Check not found."
	alreadyDecided = "This was already decided."
	notAvailable   = "This is not available right now. Please try again."
	somethingWrong = "Something went wrong. Please try again."
)

// newCheckAPI is newAPI with file storage, a fingerprint key and Bilal, who is a
// Verification Officer. It returns his Authorization header.
func newCheckAPI(t *testing.T) (*api, string) {
	t.Helper()
	_, photos := testr2.New(t)
	idFiles, idImages := testr2.New(t)
	a := newAPIWith(t, &api{photos: photos, idImages: idImages, idFiles: idFiles, fingerprintKey: []byte("fake-key-that-is-32-characters-ok")})
	a.addAdmins(t, "bilal", "verification_officer")
	return a, "Bearer " + a.logIn(t, "bilal@example.com")
}

// text returns the one text that a query finds.
func (a *api) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var text string
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// submitCandidate makes a candidate who has just sent an ID card from Pakistan. It
// returns the ID of the check.
func (a *api) submitCandidate(t *testing.T, name string) string {
	t.Helper()
	return a.text(t, `WITH
		account AS (INSERT INTO accounts (email, type, country) VALUES (lower($1) || '@example.com', 'candidate', 'PK') RETURNING id),
		candidate AS (INSERT INTO candidates (account_id, first_name, last_name, gender, date_of_birth, verification_status, approval_status)
			SELECT id, $1, 'Khan', 'female', '2000-01-31', 'pending', 'pending' FROM account RETURNING id)
		INSERT INTO identity_checks (candidate_id, first_name, last_name, gender, date_of_birth, document_type,
			document_country, front_file, back_file, selfie_file)
		SELECT id, $1, 'Khan', 'female', '2000-01-31', 'national_id', 'PK', gen_random_uuid(), gen_random_uuid(), gen_random_uuid()
		FROM candidate RETURNING id::text`, name)
}

// candidateOf returns the ID of the candidate of a check.
func (a *api) candidateOf(t *testing.T, check string) string {
	t.Helper()
	return a.text(t, "SELECT candidate_id::text FROM identity_checks WHERE id = $1", check)
}

// checkPage is the answer of the queue.
type checkPage struct {
	Data []struct{ ID, Kind, Name, SubmittedAt string }
	Meta struct{ Page, PageSize, Total int }
}

func (a *api) readQueue(t *testing.T, admin, page string) checkPage {
	t.Helper()
	res := a.call("GET", checksURL+page, admin)
	var got checkPage
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK || got.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	return got
}

// names returns who is in the queue, in this order.
func (p checkPage) names() string {
	var names []string
	for _, one := range p.Data {
		names = append(names, one.Name)
	}
	return strings.Join(names, ", ")
}

func TestTheQueueShowsWhoeverWaitsLongestFirst(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 0 || got.Meta.Total != 0 {
		t.Errorf("expected an empty queue, got %+v", got)
	}
	for name, sent := range map[string]string{"Hafsa": "2026-12-02", "Ayesha": "2026-12-01", "Maryam": "2026-12-03", "Gone": "2026-11-01", "Left": "2026-11-02"} {
		a.exec(t, "UPDATE identity_checks SET created_at = $2::text::timestamptz WHERE id = $1", a.submitCandidate(t, name), sent+"T10:00:00Z")
	}
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE first_name = 'Gone'")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'left@example.com'")
	a.exec(t, "UPDATE candidates SET last_name = NULL") // the queue shows what was sent
	a.exec(t, "UPDATE identity_checks SET last_name = NULL WHERE first_name = 'Maryam'")

	got := a.readQueue(t, bilal, "")

	if got.names() != "Ayesha Khan, Hafsa Khan, Maryam" || got.Meta.Total != 3 || got.Meta.Page != 1 || got.Meta.PageSize != 50 {
		t.Errorf("wrong queue: %+v", got)
	}
	first := got.Data[0]
	if first.ID != a.text(t, "SELECT id::text FROM identity_checks WHERE first_name = 'Ayesha'") ||
		first.Kind != "first" || first.SubmittedAt != "2026-12-01T10:00:00Z" {
		t.Errorf("wrong item: %+v", first)
	}
}

func TestTheQueueHas50OnAPage(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	for i := range 51 {
		a.submitCandidate(t, "Hafsa"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if one, two := a.readQueue(t, bilal, "?page=1"), a.readQueue(t, bilal, "?page=2"); len(one.Data) != 50 || len(two.Data) != 1 ||
		two.Meta.Page != 2 || two.Meta.Total != 51 {
		t.Errorf("expected 50 and 1 of 51, got %d and %d, %+v", len(one.Data), len(two.Data), two.Meta)
	}
	expectError(t, a.call("GET", checksURL+"?page=0", bilal), http.StatusBadRequest, "page", "Please enter a page number from 1.")
}

func TestAnOfficerSeesExactlyWhatWasSent(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	candidate := a.candidateOf(t, check)
	a.exec(t, `INSERT INTO photos (id, candidate_id, position, removed_at) VALUES
		(gen_random_uuid(), $1, 1, now()), (gen_random_uuid(), $1, 3, NULL), (gen_random_uuid(), $1, 2, NULL)`, candidate)
	// Every picture is a text here, so the test can see which one a link opens.
	for _, kind := range []string{"front", "back", "selfie"} {
		if err := a.idImages.SaveJPEG(t.Context(), a.text(t, "SELECT "+kind+"_file::text FROM identity_checks"), []byte("the "+kind)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.photos.SaveJPEG(t.Context(), a.text(t, "SELECT id::text FROM photos WHERE position = 2"), []byte("the mainPhoto")); err != nil {
		t.Fatal(err)
	}

	res := a.call("GET", checksURL+"/"+check, bilal)

	var got map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	images, _ := got["images"].(map[string]any)
	if len(images) != 4 {
		t.Fatalf("expected 4 images, got %v", images)
	}
	for kind, link := range images {
		picture, err := http.Get(link.(string))
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(picture.Body)
		picture.Body.Close()
		if string(content) != "the "+kind {
			t.Errorf("the link of %s opens %q", kind, content)
		}
	}
	delete(got, "images")
	if got["submittedAt"] == nil {
		t.Error("submittedAt is missing")
	}
	delete(got, "submittedAt")
	rest, _ := json.Marshal(got)
	if want := `{"candidateId":"` + candidate + `","current":null,"dateOfBirth":"2000-01-31",` +
		`"document":{"country":"PK","type":"national_id"},"firstName":"Hafsa","gender":"female","id":"` + check +
		`","kind":"first","lastName":"Khan","representativeId":null}`; string(rest) != want {
		t.Errorf("expected %s, got %s", want, rest)
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=identity_viewed")
	if len(log.Data) != 1 {
		t.Fatalf("expected one view in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "bilal@example.com", "identity_viewed", candidate, "", "")
}

func TestAPassportHasNoBackAndAPhotoMayBeGone(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	a.exec(t, "UPDATE identity_checks SET document_type = 'passport', back_file = NULL")

	res := a.call("GET", checksURL+"/"+check, bilal)
	if body := res.Body.String(); res.Code != http.StatusOK || !strings.Contains(body, `"back":null`) || !strings.Contains(body, `"mainPhoto":null`) {
		t.Errorf("expected null for both, got %d %s", res.Code, body)
	}
}

func TestAnOfficerSeesNothingWhenTheViewCannotBeRecorded(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away")

	expectError(t, a.call("GET", checksURL+"/"+check, bilal), http.StatusInternalServerError, "", somethingWrong)
}

func TestAnUnknownOrDeletedCheckIsNotFound(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	deleted := a.submitCandidate(t, "Hafsa")
	a.exec(t, "UPDATE candidates SET deleted_at = now()")

	for _, id := range []string{deleted, "00000000-0000-4000-8000-000000000000", "hafsa"} {
		for _, res := range a.useCheck(id, bilal) {
			expectError(t, res, http.StatusNotFound, "", checkNotFound)
		}
	}
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("expected nothing in the audit log, got %d", n)
	}
}

func TestWithoutFileStorageACheckCannotBeOpened(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	check := a.submitCandidate(t, "Hafsa")

	expectError(t, a.call("GET", checksURL+"/"+check, "Bearer "+a.logIn(t, "sana@example.com")), http.StatusServiceUnavailable, "", notAvailable)
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Error("nothing was shown, so it must not be in the audit log")
	}
}

const goodApproval = `{"documentNumber":"35202-1234567-1","expiresOn":"2099-05-31"}`

// useCheck opens, approves and rejects one check.
func (a *api) useCheck(id, admin string) []*httptest.ResponseRecorder {
	return []*httptest.ResponseRecorder{
		a.call("GET", checksURL+"/"+id, admin),
		a.approve(id, admin, goodApproval),
		a.reject(id, admin, "document_unclear"),
	}
}

func (a *api) approve(id, admin, body string) *httptest.ResponseRecorder {
	return a.send("POST", checksURL+"/"+id+"/approve", admin, body)
}

func (a *api) reject(id, admin, reason string) *httptest.ResponseRecorder {
	return a.send("POST", checksURL+"/"+id+"/reject", admin, `{"reason":"`+reason+`"}`)
}

// expectStatus checks the check and its candidate together, such as "approved verified".
func (a *api) expectStatus(t *testing.T, check, want string) {
	t.Helper()
	if got := a.text(t, `SELECT status || ' ' || verification_status FROM identity_checks
		JOIN candidates ON candidates.id = candidate_id WHERE identity_checks.id = $1`, check); got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestOnlyOfficersAndAdminsCanCheckAnIdentity(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")

	for _, role := range []string{"senior_moderator", "moderator", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'bilal@example.com'", role)
		for _, res := range append(a.useCheck(check, bilal), a.call("GET", checksURL, bilal)) {
			expectError(t, res, http.StatusForbidden, "", notAllowed)
		}
	}
	for _, res := range append(a.useCheck(check, ""), a.call("GET", checksURL, "")) {
		expectError(t, res, http.StatusUnauthorized, "", logInAgain)
	}
	a.expectStatus(t, check, "pending pending")

	for _, role := range []string{"super_admin", "admin", "verification_officer"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'bilal@example.com'", role)
		a.readQueue(t, bilal, "")
		if res := a.call("GET", checksURL+"/"+check, bilal); res.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", role, res.Code)
		}
	}
}

func TestAnApprovedCandidateIsVerified(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check, other := a.submitCandidate(t, "Hafsa"), a.submitCandidate(t, "Ayesha")

	expectJSON(t, a.approve(check, bilal, goodApproval), http.StatusNoContent, "")

	a.expectStatus(t, check, "approved verified")
	a.expectStatus(t, other, "pending pending")
	if got := a.readQueue(t, bilal, "").names(); got != "Ayesha Khan" {
		t.Errorf("expected only Ayesha in the queue, got %q", got)
	}
	if got := a.text(t, `SELECT concat_ws(' ', approval_status, expires_on, email, decided_at > now() - interval '1 minute')
		FROM identity_checks AS checks JOIN candidates ON candidates.id = candidate_id JOIN admin_users ON admin_users.id = decided_by
		WHERE checks.id = $1`, check); got != "pending 2099-05-31 bilal@example.com t" {
		t.Errorf("wrong decision: %s", got)
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=identity_approved")
	if len(log.Data) != 1 {
		t.Fatalf("expected one approval in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "bilal@example.com", "identity_approved", a.candidateOf(t, check), "", "")
}

func TestADocumentCanHaveNoExpiryDateOrEndToday(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	lifetime, today := a.submitCandidate(t, "Hafsa"), a.submitCandidate(t, "Ayesha")

	expectJSON(t, a.approve(lifetime, bilal, `{"documentNumber":"1111","expiresOn":null,"noExpiry":true}`), http.StatusNoContent, "")
	// The document is still valid on its last day.
	expectJSON(t, a.approve(today, bilal, `{"documentNumber":"2222","expiresOn":"`+time.Now().UTC().Format(time.DateOnly)+`"}`), http.StatusNoContent, "")

	a.expectStatus(t, lifetime, "approved verified")
	a.expectStatus(t, today, "approved verified")
	if n := a.count(t, "SELECT count(*) FROM identity_checks WHERE expires_on IS NULL"); n != 1 {
		t.Errorf("expected one document without an expiry date, got %d", n)
	}
}

func TestABadApprovalIsRefused(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	const badNumber = "Please enter the document number, with only letters A to Z and digits."
	const badDate = "Please enter a date such as 2031-12-31, or choose that it has no expiry date."

	for body, want := range map[string][2]string{
		`{}`: {"documentNumber", badNumber},
		`{"documentNumber":" - ","expiresOn":"2099-01-01"}`:                             {"documentNumber", badNumber},
		`{"documentNumber":"123","expiresOn":"2099-01-01"}`:                             {"documentNumber", badNumber},
		`{"documentNumber":"` + strings.Repeat("1", 31) + `","expiresOn":"2099-01-01"}`: {"documentNumber", badNumber},
		`{"documentNumber":"١٢٣٤٥٦","expiresOn":"2099-01-01"}`:                          {"documentNumber", badNumber},
		`{"documentNumber":"1234"}`:                                                     {"expiresOn", badDate},
		`{"documentNumber":"1234","expiresOn":"31-12-2099"}`:                            {"expiresOn", badDate},
		`{"documentNumber":"1234","expiresOn":"2099-02-30"}`:                            {"expiresOn", badDate},
		`{"documentNumber":"1234","expiresOn":"2099-01-01","noExpiry":true}`:            {"expiresOn", badDate},
		`{"documentNumber":"1234","expiresOn":"` + yesterday() + `"}`:                   {"expiresOn", "This document has expired. Please reject it."},
	} {
		expectError(t, a.approve(check, bilal, body), http.StatusBadRequest, want[0], want[1])
	}
	for _, reason := range []string{"", "ugly", "Under_18"} {
		expectError(t, a.reject(check, bilal, reason), http.StatusBadRequest, "reason", "Please choose a reason.")
	}
	a.expectStatus(t, check, "pending pending")
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("expected nothing in the audit log, got %d", n)
	}
}

func yesterday() string { return time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly) }

func TestTheReasonDecidesWhetherSomeoneCanSendAgain(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	for reason, want := range map[string]string{
		"document_expired": "resubmission_required", "document_not_accepted": "resubmission_required",
		"document_unclear": "resubmission_required", "selfie_unclear": "resubmission_required",
		"selfie_mismatch": "resubmission_required", "details_mismatch": "resubmission_required",
		"under_18": "rejected", "fake_document": "rejected", "already_used": "rejected",
	} {
		check := a.submitCandidate(t, reason)
		expectJSON(t, a.reject(check, bilal, reason), http.StatusNoContent, "")
		a.expectStatus(t, check, "rejected "+want)
		if got := a.text(t, "SELECT reject_reason FROM identity_checks WHERE id = $1", check); got != reason {
			t.Errorf("expected the reason %s, got %s", reason, got)
		}
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=identity_rejected")
	if len(log.Data) != 9 {
		t.Fatalf("expected nine rejections in the audit log, got %d", len(log.Data))
	}
	last := a.text(t, "SELECT candidate_id::text FROM identity_checks ORDER BY decided_at DESC LIMIT 1")
	expectEntry(t, log.Data[0], "bilal@example.com", "identity_rejected", last, "", "")
}

func TestTwoCandidatesCannotUseTheSameDocument(t *testing.T) {
	t.Parallel()
	const used = "This document is already used by another profile."
	a, bilal := newCheckAPI(t)
	hafsa, ayesha := a.submitCandidate(t, "Hafsa"), a.submitCandidate(t, "Ayesha")
	expectJSON(t, a.approve(hafsa, bilal, `{"documentNumber":"ab 352-02","noExpiry":true}`), http.StatusNoContent, "")

	for _, number := range []string{"ab 352-02", "AB35202", " a-b-3-5-2-0-2 "} {
		expectError(t, a.approve(ayesha, bilal, `{"documentNumber":"`+number+`","noExpiry":true}`), http.StatusConflict, "", used)
	}
	a.expectStatus(t, ayesha, "pending pending")
	expectJSON(t, a.reject(ayesha, bilal, "already_used"), http.StatusNoContent, "")

	// The same number on another type of document, or from another country, is another document.
	for name, change := range map[string]string{
		"Maryam": "document_country = 'GB'", "Zainab": "document_type = 'passport', back_file = NULL",
	} {
		check := a.submitCandidate(t, name)
		a.exec(t, "UPDATE identity_checks SET "+change+" WHERE id = $1", check)
		expectJSON(t, a.approve(check, bilal, `{"documentNumber":"AB35202","noExpiry":true}`), http.StatusNoContent, "")
	}

	// Hafsa herself can use it again, and so can others after her profile is deleted.
	a.exec(t, `INSERT INTO identity_checks (candidate_id, first_name, gender, date_of_birth, document_type, document_country, front_file, back_file, selfie_file)
		SELECT candidate_id, first_name, gender, date_of_birth, document_type, document_country, front_file, back_file, selfie_file
		FROM identity_checks WHERE id = $1`, hafsa)
	again := a.text(t, "SELECT id::text FROM identity_checks WHERE first_name = 'Hafsa' AND status = 'pending'")
	expectJSON(t, a.approve(again, bilal, `{"documentNumber":"AB35202","noExpiry":true}`), http.StatusNoContent, "")
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'hafsa@example.com'")
	expectJSON(t, a.approve(a.submitCandidate(t, "Noor"), bilal, `{"documentNumber":"AB35202","noExpiry":true}`), http.StatusNoContent, "")
}

func TestTheDocumentNumberIsNeverSaved(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	expectJSON(t, a.approve(check, bilal, goodApproval), http.StatusNoContent, "")

	for _, table := range []string{"identity_checks", "candidates", "audit_log"} {
		if n := a.count(t, "SELECT count(*) FROM "+table+` AS r WHERE r::text LIKE '%1234567%'`); n != 0 {
			t.Errorf("the number is in %s", table)
		}
	}
	// Without the secret key nobody can make the fingerprint, so trying every number is no use.
	if n := a.count(t, `SELECT count(*) FROM identity_checks WHERE length(number_fingerprint) = 32
		AND number_fingerprint NOT IN (sha256('3520212345671'), sha256('national_id|PK|3520212345671'))`); n != 1 {
		t.Error("expected a fingerprint made with the key")
	}
}

func TestOnlyTheFirstDecisionCounts(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	sana := "Bearer " + a.logIn(t, "sana@example.com")

	var approved, rejected *httptest.ResponseRecorder
	var group sync.WaitGroup
	group.Go(func() { approved = a.approve(check, bilal, goodApproval) })
	group.Go(func() { rejected = a.reject(check, sana, "fake_document") })
	group.Wait()

	first, second, want := approved, rejected, "approved verified"
	if rejected.Code == http.StatusNoContent {
		first, second, want = rejected, approved, "rejected rejected"
	}
	expectJSON(t, first, http.StatusNoContent, "")
	expectError(t, second, http.StatusConflict, "", alreadyDecided)
	a.expectStatus(t, check, want)
	for _, res := range a.useCheck(check, bilal) {
		expectError(t, res, http.StatusConflict, "", alreadyDecided)
	}
	if n := a.count(t, "SELECT count(*) FROM audit_log"); n != 1 {
		t.Errorf("expected one decision in the audit log, got %d", n)
	}
}

func TestTheSameDocumentIsApprovedOnceAlsoAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	checks := []string{a.submitCandidate(t, "Hafsa"), a.submitCandidate(t, "Ayesha"), a.submitCandidate(t, "Maryam")}

	var group sync.WaitGroup
	for _, check := range checks {
		group.Go(func() { a.approve(check, bilal, goodApproval) })
	}
	group.Wait()

	if n := a.count(t, "SELECT count(*) FROM candidates WHERE verification_status = 'verified'"); n != 1 {
		t.Errorf("expected one verified candidate, got %d", n)
	}
}

func TestADecisionThatCannotBeRecordedIsNotSaved(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.submitCandidate(t, "Hafsa")
	a.exec(t, "ALTER TABLE audit_log RENAME TO audit_log_away")

	expectError(t, a.approve(check, bilal, goodApproval), http.StatusInternalServerError, "", somethingWrong)
	expectError(t, a.reject(check, bilal, "under_18"), http.StatusInternalServerError, "", somethingWrong)
	a.expectStatus(t, check, "pending pending")
}

func TestWithoutTheFingerprintKeyNobodyIsApproved(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	check, sana := a.submitCandidate(t, "Hafsa"), "Bearer "+a.logIn(t, "sana@example.com")

	expectError(t, a.approve(check, sana, goodApproval), http.StatusServiceUnavailable, "", notAvailable)
	a.expectStatus(t, check, "pending pending")
	expectJSON(t, a.reject(check, sana, "document_unclear"), http.StatusNoContent, "") // needs no key
}

func TestTheCandidateHearsThatThereIsNewsButNotWhat(t *testing.T) {
	t.Parallel()
	const news = "@example.com: There is news about your Ejaab review."
	a, bilal := newCheckAPI(t)
	hafsa, ayesha := a.submitCandidate(t, "Hafsa"), a.submitCandidate(t, "Ayesha")
	a.exec(t, `WITH father AS (INSERT INTO accounts (email, type, country) VALUES ('farhan@example.com', 'representative', 'PK') RETURNING id),
		named AS (INSERT INTO representatives (account_id, first_name) SELECT id, 'Farhan' FROM father RETURNING account_id)
		INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
		SELECT $1::text::uuid, account_id, 'father', 'full_manager', ARRAY['edit_profile'] FROM named`, a.candidateOf(t, hafsa))

	expectJSON(t, a.reject(hafsa, bilal, "selfie_unclear"), http.StatusNoContent, "")
	a.notices.Expect(t, "hafsa"+news) // and nothing for Farhan
	expectJSON(t, a.approve(ayesha, bilal, goodApproval), http.StatusNoContent, "")
	a.notices.Expect(t, "ayesha"+news)

	// These decisions don't count, so there is no news.
	a.approve(hafsa, bilal, goodApproval)
	a.reject(ayesha, bilal, "under_18")
	a.reject(a.submitCandidate(t, "Maryam"), bilal, "ugly")
	a.notices.Expect(t)
}

func TestTheNewsOpensTheReviewOnAPhone(t *testing.T) {
	t.Parallel()
	pushed := make(chan string, 10)
	expo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		io.WriteString(w, `{"data":[{"status":"ok"}]}`)
		pushed <- string(body)
	}))
	t.Cleanup(expo.Close)
	a := newAPIWith(t, &api{expoURL: expo.URL})
	check, sana := a.submitCandidate(t, "Hafsa"), "Bearer "+a.logIn(t, "sana@example.com")
	a.exec(t, `WITH login AS (INSERT INTO sessions (account_id, refresh_token_hash, expires_at)
			SELECT id, '\x01', now() + interval '90 days' FROM accounts WHERE email = 'hafsa@example.com' RETURNING id)
		INSERT INTO push_tokens (token, session_id) SELECT 'ExponentPushToken[fake-phone-of-hafsa]', id FROM login`)

	expectJSON(t, a.reject(check, sana, "fake_document"), http.StatusNoContent, "")

	select {
	case got := <-pushed:
		const want = `[{"body":"There is news about your Ejaab review.","data":{"type":"review_updated"},"to":"ExponentPushToken[fake-phone-of-hafsa]"}]`
		if got != want {
			t.Errorf("expected %s, got %s", want, got)
		}
	case <-time.After(10 * time.Second):
		t.Error("the phone got nothing")
	}
	a.notices.Expect(t) // no email as well
}
