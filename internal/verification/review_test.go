package verification

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	reviewURL = "/api/v1/profile/review"
	submitURL = "/api/v1/profile/submit"
	basicsURL = "/api/v1/profile/basics"
	ownURL    = "/api/v1/account/candidate"

	incomplete    = `{"canSubmit":false,"discoverable":false,"identity":{"final":false,"inReview":false,"reason":null,"status":"not_submitted"},"profile":{"note":null,"reasons":[],"status":"draft"}}`
	ready         = `{"canSubmit":true,"discoverable":false,"identity":{"final":false,"inReview":false,"reason":null,"status":"not_submitted"},"profile":{"note":null,"reasons":[],"status":"draft"}}`
	submitted     = `{"canSubmit":false,"discoverable":false,"identity":{"final":false,"inReview":true,"reason":null,"status":"pending"},"profile":{"note":null,"reasons":[],"status":"pending"}}`
	nothingToSend = `{"errors":[],"message":"There is nothing to submit.","statusCode":409}`
	inReview      = `{"errors":[],"message":"We are checking your identity. You can change this afterwards.","statusCode":409}`
	isVerified    = `{"errors":[],"message":"Your identity is already verified.","statusCode":409}`

	notVerified = `{"errors":[],"message":"Your identity could not be verified. Please contact support.","statusCode":409}`

	joinAli = "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'"
)

// fillIn gives the only candidate every answer and a photo that are needed.
func (a *app) fillIn(t *testing.T) {
	t.Helper()
	a.exec(t, `UPDATE candidates SET first_name = 'Ali', last_name = 'Khan', nationalities = '{PK}', country = 'PK',
		marital_status = 'never_married', sect = 'sunni', city_id = `+city)
	a.exec(t, "INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, 1 FROM candidates")
}

// city is a city in Pakistan, as SQL.
const city = `(SELECT cities.id FROM options AS cities JOIN options AS parents ON parents.id = cities.parent_id
	WHERE cities.list = 'city' AND parents.name = 'PK' ORDER BY cities.name LIMIT 1)`

// sendID sends an ID card and, with the token of the candidate, the selfie.
func (a *app) sendID(t *testing.T, token, candidate string) {
	t.Helper()
	small := testr2.Picture(t, 400, 400)
	a.save(t, documentURL, token, idCard)
	a.save(t, imagesURL+"front", token, small)
	a.save(t, imagesURL+"back", token, small)
	if candidate != "" {
		a.save(t, imagesURL+"selfie", candidate, small)
	}
}

// readyAli signs up a candidate with everything that is needed.
func (a *app) readyAli(t *testing.T) string {
	t.Helper()
	ali := a.ali(t)
	a.fillIn(t)
	a.sendID(t, ali, ali)
	return ali
}

func (a *app) submit(t *testing.T, token string) {
	t.Helper()
	expect(t, a.send("POST", submitURL, token, ""), http.StatusNoContent, "")
}

// decide saves what an officer decided about every check: "approved" or "rejected".
func (a *app) decide(t *testing.T, status string) {
	t.Helper()
	a.exec(t, "INSERT INTO admin_users (email, role) VALUES ('bilal@example.com', 'verification_officer')")
	a.exec(t, `UPDATE identity_checks SET status = $1, decided_by = admin_users.id, decided_at = now(),
		reject_reason = CASE WHEN $1 = 'rejected' THEN 'document_unclear' END,
		number_fingerprint = CASE WHEN $1 = 'approved' THEN '\x01'::bytea END FROM admin_users`, status)
}

// reject saves that an officer rejected the open check for this reason.
func (a *app) reject(t *testing.T, reason, newStatus string) {
	t.Helper()
	a.exec(t, `INSERT INTO admin_users (email, role) SELECT 'bilal@example.com', 'verification_officer'
		WHERE NOT EXISTS (SELECT 1 FROM admin_users)`)
	a.exec(t, `UPDATE representatives SET verification_status = $1 FROM identity_checks
		WHERE representative_id = account_id AND status = 'pending'`, newStatus)
	a.exec(t, `UPDATE identity_checks SET status = 'rejected', reject_reason = $1, decided_by = admin_users.id, decided_at = now()
		FROM admin_users WHERE identity_checks.status = 'pending'`, reason)
	a.exec(t, "UPDATE candidates SET verification_status = $1 WHERE id IN (SELECT candidate_id FROM identity_checks)", newStatus)
}

// sendAgain is the review of someone whose identity was rejected, but not for good.
func sendAgain(reason string) string {
	return `{"canSubmit":true,"discoverable":false,"identity":{"final":false,"inReview":false,"reason":"` + reason +
		`","status":"resubmission_required"},"profile":{"note":null,"reasons":[],"status":"pending"}}`
}

// expectReview checks the whole review of someone without a changed identity, a rejected
// edit or an ID that expires, so want doesn't have those three.
func (a *app) expectReview(t *testing.T, token, want string) {
	t.Helper()
	want = strings.Replace(want, `,"profile":`, `,"identityChange":null,"profile":`, 1)
	want = strings.Replace(want, `"identity":{`, `"identity":{"documentExpiresOn":null,`, 1)
	want = strings.TrimSuffix(want, "}") + `,"rejectedEdits":[]}`
	expect(t, a.send("GET", reviewURL, token, ""), http.StatusOK, want)
}

// expectMissing checks that a submission is refused, and that exactly these are named.
func expectMissing(t *testing.T, res *httptest.ResponseRecorder, fields ...string) {
	t.Helper()
	var list []string
	for _, field := range fields {
		list = append(list, `{"field":"`+field+`","message":"This is still needed."}`)
	}
	expect(t, res, http.StatusBadRequest,
		`{"errors":[`+strings.Join(list, ",")+`],"message":"Please check the details you entered.","statusCode":400}`)
}

func TestACompleteProfileIsSentForBothReviews(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.expectReview(t, ali, ready)

	a.submit(t, ali)

	a.expectReview(t, ali, submitted)
	a.notices.Expect(t) // he did it himself
	// The officer gets a copy of exactly what was sent.
	if got := a.query(t, `SELECT concat_ws(' ', checks.status, checks.first_name, checks.last_name, checks.gender,
			checks.date_of_birth, checks.document_type, checks.document_country,
			checks.front_file = files.front_file, checks.back_file = files.back_file, checks.selfie_file = files.selfie_file)
		FROM identity_checks AS checks JOIN identity_files AS files USING (candidate_id)`); got != "pending Ali Khan male 2000-01-01 national_id PK t t t" {
		t.Errorf("wrong copy for the officer: %s", got)
	}
	if got := a.query(t, "SELECT string_agg(kind || ' ' || status, ', ') FROM profile_reviews"); got != "profile pending" {
		t.Errorf("wrong reviews for the moderator: %s", got)
	}
}

func TestAPassportIsSentWithoutABack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.fillIn(t)
	a.save(t, documentURL, ali, passport)
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 400, 400))
	a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 400, 400))

	a.submit(t, ali)
	a.expectReview(t, ali, submitted)
}

func TestEveryMissingThingIsNamed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.expectReview(t, ali, incomplete) // as every profile from before this slice
	expectMissing(t, a.send("POST", submitURL, ali, ""),
		"firstName", "nationalities", "city", "maritalStatus", "sect", "photo", "document", "front", "selfie")

	a.fillIn(t)
	a.save(t, documentURL, ali, idCard)
	expectMissing(t, a.send("POST", submitURL, ali, ""), "front", "back", "selfie")

	a.sendID(t, ali, ali)
	a.exec(t, "UPDATE photos SET removed_at = now()")
	a.exec(t, "UPDATE identity_files SET front_file = NULL")
	expectMissing(t, a.send("POST", submitURL, ali, ""), "photo", "front")

	a.expectReview(t, ali, incomplete)
	if got := a.query(t, "SELECT ((SELECT count(*) FROM identity_checks) + (SELECT count(*) FROM profile_reviews))::text"); got != "0" {
		t.Errorf("expected nothing to be sent, got %s rows", got)
	}
}

func TestARepresentativeSubmitsOnlyAfterTheCandidateAgreedAndTookTheSelfie(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.fillIn(t)
	a.sendID(t, farhan, "")
	expectMissing(t, a.send("POST", submitURL, farhan, ""), "selfie", "consent")

	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	expectMissing(t, a.send("POST", submitURL, farhan, ""), "selfie")
	a.expectReview(t, farhan, incomplete)

	a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 400, 400))
	a.expectReview(t, farhan, ready)
	a.submit(t, farhan)
	a.notices.Expect(t, "ali@example.com: There is an update to your profile.")
	a.expectReview(t, farhan, submitted)
	a.expectReview(t, ali, submitted)
	if got := a.query(t, `SELECT split_part(email, '@', 1) || ' ' || action || fields::text FROM profile_history
		JOIN accounts ON accounts.id = account_id ORDER BY profile_history.created_at DESC LIMIT 1`); got != "farhan profile_submitted{}" {
		t.Errorf("wrong history: %s", got)
	}
}

func TestAnAssistantOrWaliMayNotSubmitButSeesTheStatus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.fillIn(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	a.sendID(t, ali, ali)

	for role, permissions := range map[string]string{"assistant": "{browse,shortlist}", "wali": "{read_conversations}"} {
		a.exec(t, "UPDATE representative_links SET role = $1, permissions = $2::text::text[]", role, permissions)
		expect(t, a.send("POST", submitURL, farhan, ""), http.StatusForbidden, noPermission)
		a.expectReview(t, farhan, ready)
	}
}

func TestWhatIsBeingCheckedCannotChange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	small := testr2.Picture(t, 400, 400)
	basics := func(first, last, nationality string) string {
		return `{"firstName":"` + first + `","lastName":"` + last + `","nationalities":["` + nationality +
			`"],"country":"PK","cityId":"` + a.query(t, "SELECT "+city+"::text") + `"}`
	}

	for name, c := range map[string]struct{ url, body string }{
		"first name":    {basicsURL, basics("Omar", "Khan", "PK")},
		"surname":       {basicsURL, basics("Ali", "Ahmed", "PK")},
		"gender":        {ownURL, `{"gender":"female","dateOfBirth":"2000-01-01"}`},
		"date of birth": {ownURL, `{"gender":"male","dateOfBirth":"2001-01-01"}`},
		"document":      {documentURL, passport},
		"front":         {imagesURL + "front", small},
		"back":          {imagesURL + "back", small},
		"selfie":        {imagesURL + "selfie", small},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.send("PUT", c.url, ali, c.body), http.StatusConflict, inReview)
		})
	}
	const details = `SELECT concat_ws(' ', first_name, last_name, gender, date_of_birth, nationalities) FROM candidates`
	if got := a.query(t, details); got != "Ali Khan male 2000-01-01 {PK}" {
		t.Errorf("something changed: %s", got)
	}
	if n := len(a.r2.Files()); n != 3 {
		t.Errorf("expected the 3 files that were sent, got %d", n)
	}

	a.save(t, basicsURL, ali, basics("Ali", "Khan", "GB"))
	a.save(t, ownURL, ali, `{"gender":"male","dateOfBirth":"2000-01-01"}`) // the same answers
	if got := a.query(t, details); got != "Ali Khan male 2000-01-01 {GB}" {
		t.Errorf("the other answers must still change: %s", got)
	}
}

func TestAnImageIsRefusedWhenTheProfileIsSubmittedMeanwhile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.r2.BeforePut = func() { a.send("POST", submitURL, ali, "") }

	expect(t, a.send("PUT", imagesURL+"selfie", ali, testr2.Picture(t, 600, 400)), http.StatusConflict, inReview)
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
}

func TestAVerifiedPersonCannotSendAnotherDocumentOrImage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.decide(t, "approved")
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")

	expect(t, a.send("PUT", documentURL, ali, passport), http.StatusConflict, isVerified)
	for _, kind := range []string{"front", "back", "selfie"} {
		expect(t, a.send("PUT", imagesURL+kind, ali, testr2.Picture(t, 600, 400)), http.StatusConflict, isVerified)
	}
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
}

func TestAVerifiedPersonStaysVerifiedDuringALaterCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified', approval_status = 'approved'")

	a.expectReview(t, ali, `{"canSubmit":false,"discoverable":true,"identity":{"final":false,"inReview":true,"reason":null,"status":"verified"},"profile":{"note":null,"reasons":[],"status":"approved"}}`)
}

func TestTheFilesOfTheNewestApprovedCheckStay(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]int{"approved": 4, "rejected": 3} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali := a.readyAli(t)
			a.submit(t, ali)
			a.decide(t, status)
			a.exec(t, "UPDATE candidates SET verification_status = 'expired'") // so new images are allowed

			a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 600, 400))
			if n := len(a.r2.Files()); n != want {
				t.Errorf("expected %d files, got %d", want, n)
			}
		})
	}
	t.Run("not of an older one", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		ali := a.readyAli(t)
		a.submit(t, ali)
		a.decide(t, "approved")
		a.exec(t, `INSERT INTO identity_checks (candidate_id, status, first_name, gender, date_of_birth, document_type,
				document_country, front_file, selfie_file, created_at, decided_by, decided_at, number_fingerprint)
			SELECT candidate_id, 'approved', first_name, gender, date_of_birth, 'passport', 'PK', gen_random_uuid(),
				gen_random_uuid(), created_at + interval '1 day', decided_by, decided_at, number_fingerprint FROM identity_checks`)
		a.exec(t, "UPDATE candidates SET verification_status = 'expired'")

		a.save(t, documentURL, ali, passport)
		if n := len(a.r2.Files()); n != 1 {
			t.Errorf("expected only the selfie, got %d files", n)
		}
	})
}

func TestSubmittingTwiceStartsOneCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)

	var group sync.WaitGroup
	answers := make(chan int, 4)
	for range 4 {
		group.Go(func() { answers <- a.send("POST", submitURL, ali, "").Code })
	}
	group.Wait()
	close(answers)
	count := map[int]int{}
	for status := range answers {
		count[status]++
	}
	if count[http.StatusNoContent] != 1 || count[http.StatusConflict] != 3 {
		t.Errorf("expected one 204 and three 409, got %v", count)
	}
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)
	if got := a.query(t, `SELECT (SELECT count(*) FROM identity_checks) || ' ' || (SELECT count(*) FROM profile_reviews)
		|| ' ' || (SELECT count(*) FROM profile_history WHERE action = 'profile_submitted')`); got != "1 1 1" {
		t.Errorf("expected one check, review and history entry, got %s", got)
	}
}

func TestOnlyALoggedInCandidateOrTheirRepresentativeHasAReview(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	for _, r := range []struct{ method, url string }{{"GET", reviewURL}, {"POST", submitURL}} {
		for _, name := range []string{"hafsa", "omar"} {
			token := a.signUp(t, name+strings.ToLower(r.method), "candidate")
			expect(t, a.send(r.method, r.url, token, ""), http.StatusConflict, noProfile)
		}
		if res := a.send(r.method, r.url, "", ""); res.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d %s", res.Code, res.Body)
		}
	}
	a.expectReview(t, ali, ready) // nobody else changed it
}

func TestARejectedPersonSeesWhy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)

	a.reject(t, "selfie_unclear", "resubmission_required")

	a.expectReview(t, ali, sendAgain("selfie_unclear"))
}

func TestANewSelfieIsSentInANewCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.exec(t, "UPDATE profile_reviews SET created_at = '2026-12-01T10:00:00Z'")
	a.reject(t, "selfie_unclear", "resubmission_required")

	a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)

	a.expectReview(t, ali, submitted) // the old reason is gone
	if got := a.query(t, `SELECT string_agg(checks.status || ' ' || (checks.selfie_file = files.selfie_file), ', ' ORDER BY checks.created_at)
		FROM identity_checks AS checks JOIN identity_files AS files USING (candidate_id)`); got != "rejected false, pending true" {
		t.Errorf("expected a new check with the new selfie, got %s", got)
	}
	// Only the identity was rejected, so the profile keeps its place in the other queue.
	if got := a.query(t, `SELECT string_agg(status || ' ' || (created_at = '2026-12-01T10:00:00Z'), ', ') FROM profile_reviews`); got != "pending true" {
		t.Errorf("expected the same profile review, got %s", got)
	}
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)

	a.reject(t, "selfie_mismatch", "resubmission_required")
	a.expectReview(t, ali, sendAgain("selfie_mismatch")) // the newest reason
}

func TestWrongDetailsCanBeCorrectedAndSentAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.reject(t, "details_mismatch", "resubmission_required")

	a.save(t, ownURL, ali, `{"gender":"male","dateOfBirth":"1999-02-03"}`)
	a.save(t, basicsURL, ali, `{"firstName":"Omar","lastName":"Ahmed","nationalities":["PK"],"country":"PK","cityId":"`+
		a.query(t, "SELECT "+city+"::text")+`"}`)
	a.submit(t, ali)

	if got := a.query(t, `SELECT concat_ws(' ', first_name, last_name, gender, date_of_birth) FROM identity_checks
		WHERE status = 'pending'`); got != "Omar Ahmed male 1999-02-03" {
		t.Errorf("the officer must get the new details, got %s", got)
	}
}

func TestTheSameThingsCanBeSentAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.reject(t, "document_unclear", "resubmission_required")

	a.submit(t, ali)

	a.expectReview(t, ali, submitted)
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
}

func TestAfterAFinalRejectionNothingCanBeSent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	for _, reason := range []string{"under_18", "fake_document", "already_used"} {
		a.exec(t, "UPDATE identity_checks SET status = 'pending', reject_reason = NULL, decided_by = NULL, decided_at = NULL")
		a.reject(t, reason, "rejected")
		a.expectReview(t, ali, `{"canSubmit":false,"discoverable":false,"identity":{"final":true,"inReview":false,"reason":"`+reason+
			`","status":"rejected"},"profile":{"note":null,"reasons":[],"status":"pending"}}`)
	}

	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, notVerified)
	expect(t, a.send("PUT", documentURL, ali, passport), http.StatusConflict, notVerified)
	for _, kind := range []string{"front", "back", "selfie"} {
		expect(t, a.send("PUT", imagesURL+kind, ali, testr2.Picture(t, 600, 400)), http.StatusConflict, notVerified)
	}
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
}

func TestARepresentativeSeesTheReasonAndSendsAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.fillIn(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	a.sendID(t, ali, ali)
	a.submit(t, ali)
	a.reject(t, "document_unclear", "resubmission_required")

	a.expectReview(t, farhan, sendAgain("document_unclear"))
	a.submit(t, farhan)
	a.expectReview(t, farhan, submitted)
}

// decideProfile saves what a moderator decided about the open profile review.
func (a *app) decideProfile(t *testing.T, status, reasons string, note any) {
	t.Helper()
	a.exec(t, `UPDATE profile_reviews SET status = $1, reject_reasons = $2::text::text[], note = $3, decided_at = now(),
		decided_by = (SELECT id FROM admin_users LIMIT 1) WHERE status = 'pending'`, status, reasons, note)
	a.exec(t, "UPDATE candidates SET approval_status = $1", status)
}

func TestARejectedProfileIsCorrectedAndOnlyItsReviewStartsAgain(t *testing.T) {
	t.Parallel()
	const verified = `"identity":{"final":false,"inReview":false,"reason":null,"status":"verified"}`
	a := newApp(t)
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.decide(t, "approved")
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
	a.exec(t, "UPDATE profile_reviews SET created_at = now() - interval '1 day'")

	a.decideProfile(t, "rejected", "{text_caste_or_complexion,other}", "Please remove this.")
	a.expectReview(t, ali, `{"canSubmit":true,"discoverable":false,`+verified+
		`,"profile":{"note":"Please remove this.","reasons":["text_caste_or_complexion","other"],"status":"rejected"}}`)

	a.submit(t, ali)
	a.expectReview(t, ali, `{"canSubmit":false,"discoverable":false,`+verified+`,"profile":{"note":null,"reasons":[],"status":"pending"}}`)
	if got := a.query(t, `SELECT (SELECT string_agg(status, ' ') FROM identity_checks) || ', ' ||
		(SELECT string_agg(status, ' ' ORDER BY created_at) FROM profile_reviews)`); got != "approved, rejected pending" {
		t.Errorf("expected only a new profile review, got %s", got)
	}
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)

	a.decideProfile(t, "approved", "{}", nil)
	a.expectReview(t, ali, `{"canSubmit":false,"discoverable":true,`+verified+`,"profile":{"note":null,"reasons":[],"status":"approved"}}`)
}

func TestOnlyAVerifiedAndApprovedProfileIsDiscoverable(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.ali(t)
	found := func() string { return a.query(t, "SELECT count(*)::text FROM discoverable_candidates") }

	for _, identity := range []string{"not_submitted", "pending", "verified", "resubmission_required", "rejected", "expired"} {
		for _, approval := range []string{"draft", "pending", "approved", "rejected"} {
			a.exec(t, "UPDATE candidates SET verification_status = $1, approval_status = $2", identity, approval)
			want := "0"
			if identity == "verified" && approval == "approved" {
				want = "1"
			}
			if got := found(); got != want {
				t.Errorf("%s and %s: expected %s, got %s", identity, approval, want, got)
			}
		}
	}

	a.exec(t, "UPDATE candidates SET verification_status = 'verified', approval_status = 'approved'")
	for _, c := range []struct{ change, undo string }{
		{"UPDATE accounts SET deleted_at = now()", "UPDATE accounts SET deleted_at = NULL"},
		{"UPDATE candidates SET deleted_at = now()", "UPDATE candidates SET deleted_at = NULL"},
		{"UPDATE candidates SET account_id = NULL", ""}, // a draft without an owner
	} {
		a.exec(t, c.change)
		if got := found(); got != "0" {
			t.Errorf("still discoverable after: %s", c.change)
		}
		if c.undo != "" {
			a.exec(t, c.undo)
		}
	}
}
