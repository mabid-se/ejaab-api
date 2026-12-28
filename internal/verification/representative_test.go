package verification

import (
	"net/http"
	"sync"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	ownIdentityURL = "/api/v1/representative/identity"
	ownDocumentURL = "/api/v1/representative/identity/document"
	ownImagesURL   = "/api/v1/representative/identity/images/"
	ownSubmitURL   = "/api/v1/representative/identity/submit"
	ownNameURL     = "/api/v1/representative"
)

// ownIdentity is the answer for a representative who has sent everything.
func ownIdentity(canSubmit, final, inReview, reason, status string) string {
	return ownIdentityWith("null", canSubmit, final, inReview, reason, status)
}

// ownIdentityWith is ownIdentity with a changed name.
func ownIdentityWith(change, canSubmit, final, inReview, reason, status string) string {
	return `{"canSubmit":` + canSubmit + `,"document":{"country":"PK","type":"national_id"},"documentExpiresOn":null,"final":` + final +
		`,"hasBack":true,"hasFront":true,"hasSelfie":true,"identityChange":` + change + `,"inReview":` + inReview + `,"reason":` + reason + `,"status":"` + status + `"}`
}

func (a *app) expectOwnIdentity(t *testing.T, token, want string) {
	t.Helper()
	expect(t, a.send("GET", ownIdentityURL, token, ""), http.StatusOK, want)
}

// sendOwnID sends a representative's own ID card and selfie.
func (a *app) sendOwnID(t *testing.T, token string) {
	t.Helper()
	a.save(t, ownDocumentURL, token, idCard)
	for _, kind := range []string{"front", "back", "selfie"} {
		a.save(t, ownImagesURL+kind, token, testr2.Picture(t, 400, 400))
	}
}

func TestARepresentativeSendsTheirOwnID(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.expectOwnIdentity(t, farhan, `{"canSubmit":false,"document":null,"documentExpiresOn":null,"final":false,"hasBack":false,"hasFront":false,"hasSelfie":false,"identityChange":null,"inReview":false,"reason":null,"status":"not_submitted"}`)

	a.sendOwnID(t, farhan)
	a.expectOwnIdentity(t, farhan, ownIdentity("true", "false", "false", "null", "not_submitted"))
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")

	a.expectOwnIdentity(t, farhan, ownIdentity("false", "false", "true", "null", "pending"))
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
	// The officer gets a copy of exactly what was sent, and nothing about the candidate.
	if got := a.query(t, `SELECT concat_ws(' ', email, checks.status, first_name, checks.document_type, checks.document_country,
			checks.front_file = files.front_file, checks.back_file = files.back_file, checks.selfie_file = files.selfie_file,
			num_nulls(checks.candidate_id, gender, date_of_birth))
		FROM identity_checks AS checks JOIN identity_files AS files USING (representative_id)
		JOIN accounts ON accounts.id = representative_id`); got != "farhan@example.com pending Farhan national_id PK t t t 3" {
		t.Errorf("wrong check: %s", got)
	}
}

const (
	onlyRepresentative = `{"errors":[],"message":"Only a representative can do this.","statusCode":409}`
	noOwnName          = `{"errors":[],"message":"Please add your own name first.","statusCode":409}`
)

// submittedFarhan signs up a representative whose own ID waits for an officer.
func (a *app) submittedFarhan(t *testing.T) string {
	t.Helper()
	farhan := a.farhan(t)
	a.sendOwnID(t, farhan)
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")
	return farhan
}

func TestTheTwoIdentitiesNeverMix(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.save(t, documentURL, farhan, passport) // the one of Ali
	a.save(t, imagesURL+"front", farhan, testr2.Picture(t, 500, 400))
	const ofAli = `{"document":{"country":"PK","type":"passport"},"hasBack":false,"hasFront":true,"hasSelfie":false}`

	a.sendOwnID(t, farhan)
	a.expectIdentity(t, farhan, ofAli)
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")

	a.expectIdentity(t, farhan, ofAli)
	a.save(t, imagesURL+"front", farhan, testr2.Picture(t, 600, 400)) // his own check doesn't stop this
	if got := a.query(t, "SELECT verification_status FROM candidates"); got != "not_submitted" {
		t.Errorf("Ali's status must not change, got %s", got)
	}
	if n := len(a.r2.Files()); n != 4 {
		t.Errorf("expected 3 files of Farhan and 1 of Ali, got %d", n)
	}
	// The candidate reads the history, so it has nothing about Farhan's own ID.
	if got := a.query(t, "SELECT count(*)::text FROM profile_history"); got != "3" {
		t.Errorf("expected only the 3 changes for Ali in the history, got %s", got)
	}

	// The limit counts for each person.
	a.exec(t, "UPDATE identity_files SET sent_at = array_fill(now(), ARRAY[30]) WHERE candidate_id IS NOT NULL")
	a.exec(t, "UPDATE representatives SET verification_status = 'resubmission_required'")
	a.exec(t, "DELETE FROM identity_checks")
	small := testr2.Picture(t, 400, 400)
	expect(t, a.send("PUT", imagesURL+"front", farhan, small), http.StatusTooManyRequests, tooMany)
	a.save(t, ownImagesURL+"front", farhan, small)
	a.exec(t, "UPDATE identity_files SET sent_at = array_fill(now(), ARRAY[30])")
	expect(t, a.send("PUT", ownImagesURL+"front", farhan, small), http.StatusTooManyRequests, tooMany)
}

func TestARepresentativeNeedsANameToSubmit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan", "representative")
	a.sendOwnID(t, farhan)
	a.expectOwnIdentity(t, farhan, ownIdentity("false", "false", "false", "null", "not_submitted"))
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusConflict, noOwnName)

	a.save(t, ownNameURL, farhan, `{"firstName":"Farhan"}`)
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")

	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Bilal"}`), http.StatusConflict, inReview)
	if got := a.query(t, "SELECT first_name FROM representatives"); got != "Farhan" {
		t.Errorf("the name must stay, got %s", got)
	}
	a.reject(t, "details_mismatch", "resubmission_required")
	a.save(t, ownNameURL, farhan, `{"firstName":"Bilal"}`)
}

func TestSomeoneWhoSentTheirIDStaysARepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan", "representative")
	a.save(t, ownDocumentURL, farhan, idCard)

	expect(t, a.send("PUT", "/api/v1/account/type", farhan, `{"type":"candidate"}`), http.StatusConflict,
		`{"errors":[],"message":"You can't change this after adding your details.","statusCode":409}`)
}

func TestTheRulesForAnIDAlsoCountForARepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	small := testr2.Picture(t, 400, 400)

	expectMissing(t, a.send("POST", ownSubmitURL, farhan, ""), "document", "front", "selfie")
	expect(t, a.send("PUT", ownImagesURL+"front", farhan, small), http.StatusConflict, noDocument)
	expectFieldError(t, a.send("PUT", ownDocumentURL, farhan, `{"type":"driving_licence","country":"PK"}`),
		"type", "Please use a passport or national ID card.")
	expect(t, a.send("PUT", ownImagesURL+"side", farhan, small), http.StatusNotFound,
		`{"errors":[],"message":"Not found.","statusCode":404}`)
	a.save(t, ownDocumentURL, farhan, idCard)
	expectMissing(t, a.send("POST", ownSubmitURL, farhan, ""), "front", "back", "selfie")
	expectFieldError(t, a.send("PUT", ownImagesURL+"front", farhan, "not a picture"), "image", "Please take the picture again.")

	// Another document deletes the old front and back.
	a.sendOwnID(t, farhan)
	a.save(t, ownDocumentURL, farhan, passport)
	if n := len(a.r2.Files()); n != 1 {
		t.Errorf("expected only the selfie, got %d files", n)
	}
}

func TestARepresentativeSubmitsOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.sendOwnID(t, farhan)

	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { a.send("POST", ownSubmitURL, farhan, "") })
	}
	group.Wait()

	if got := a.query(t, "SELECT count(*)::text FROM identity_checks"); got != "1" {
		t.Errorf("expected one check, got %s", got)
	}
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusConflict, nothingToSend)
}

func TestARepresentativesIDCannotChangeWhileItIsCheckedOrAfterwards(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.submittedFarhan(t)
	refused := func(message string) {
		t.Helper()
		expect(t, a.send("PUT", ownDocumentURL, farhan, passport), http.StatusConflict, message)
		for _, kind := range []string{"front", "back", "selfie"} {
			expect(t, a.send("PUT", ownImagesURL+kind, farhan, testr2.Picture(t, 600, 400)), http.StatusConflict, message)
		}
	}
	refused(inReview)

	a.decide(t, "approved")
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	refused(isVerified)
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusConflict, nothingToSend)
	a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})
}

func TestARejectedRepresentativeSeesWhyAndSendsAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.submittedFarhan(t)
	a.reject(t, "selfie_unclear", "resubmission_required")
	a.expectOwnIdentity(t, farhan, ownIdentity("true", "false", "false", `"selfie_unclear"`, "resubmission_required"))

	a.save(t, ownImagesURL+"selfie", farhan, testr2.Picture(t, 600, 400))
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")
	a.expectOwnIdentity(t, farhan, ownIdentity("false", "false", "true", "null", "pending"))

	a.reject(t, "fake_document", "rejected")
	a.expectOwnIdentity(t, farhan, ownIdentity("false", "true", "false", `"fake_document"`, "rejected"))
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusConflict, notVerified)
	expect(t, a.send("PUT", ownDocumentURL, farhan, passport), http.StatusConflict, notVerified)
}

func TestARemovedRepresentativeStaysVerified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.submittedFarhan(t)
	a.decide(t, "approved")
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")

	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")

	a.expectOwnIdentity(t, farhan, ownIdentity("false", "false", "false", "null", "verified"))
}

func TestAWaliCanVerifyToo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.exec(t, "UPDATE representative_links SET role = 'wali', permissions = '{read_conversations}'")

	a.sendOwnID(t, farhan)
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")
}

func TestOnlyARepresentativeHasAnOwnIdentity(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	sendAll := func(token string, status int, want string) {
		t.Helper()
		for _, r := range []struct{ method, url, body string }{
			{"GET", ownIdentityURL, ""}, {"PUT", ownDocumentURL, idCard},
			{"PUT", ownImagesURL + "selfie", testr2.Picture(t, 400, 400)}, {"POST", ownSubmitURL, ""},
		} {
			expect(t, a.send(r.method, r.url, token, r.body), status, want)
		}
	}
	sendAll("", http.StatusUnauthorized, logInAgain)
	sendAll(a.ali(t), http.StatusConflict, onlyRepresentative)

	farhan := a.signUp(t, "farhan", "representative")
	a.exec(t, "UPDATE accounts SET deleted_at = now()")
	sendAll(farhan, http.StatusUnauthorized, logInAgain)
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no files, got %d", n)
	}
}
