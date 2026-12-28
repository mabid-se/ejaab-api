package verification

import (
	"net/http"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	changeURL    = "/api/v1/profile/identity-change"
	ownChangeURL = "/api/v1/representative/identity-change"

	noChange        = `{"errors":[],"message":"There is no change to cancel.","statusCode":409}`
	onlyAliMayDoIt  = `{"errors":[],"message":"Only the candidate can change this.","statusCode":403}`
	approvedProfile = `"profile":{"note":null,"reasons":[],"status":"approved"},"rejectedEdits":[]}`
)

// verifiedAli signs up a candidate whose identity and profile were approved.
func (a *app) verifiedAli(t *testing.T) string {
	t.Helper()
	ali := a.readyAli(t)
	a.submit(t, ali)
	a.approveAli(t)
	return ali
}

func (a *app) approveAli(t *testing.T) {
	t.Helper()
	a.decide(t, "approved")
	a.decideProfile(t, "approved", "{}", nil)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
}

// surname saves Ali's basics with this surname, after the warning.
func (a *app) surname(t *testing.T, token, last string) {
	t.Helper()
	a.save(t, basicsURL, token, a.basicsWith(t, last))
}

func (a *app) basicsWith(t *testing.T, last string) string {
	t.Helper()
	return `{"firstName":"Ali","lastName":"` + last + `","nationalities":["PK"],"country":"PK","cityId":"` +
		a.query(t, "SELECT "+city+"::text") + `","confirmed":true}`
}

// expectChange checks the whole review of verified Ali, with this change and this reason.
func (a *app) expectChange(t *testing.T, token, canSubmit, inReview, reason, change string) {
	t.Helper()
	expect(t, a.send("GET", reviewURL, token, ""), http.StatusOK, `{"canSubmit":`+canSubmit+
		`,"discoverable":true,"identity":{"documentExpiresOn":null,"final":false,"inReview":`+inReview+`,"reason":`+reason+
		`,"status":"verified"},"identityChange":`+change+`,`+approvedProfile)
}

func toRaza(status string) string {
	return `{"fields":["lastName"],"firstName":"Ali","lastName":"Raza","status":"` + status + `"}`
}

func TestAChangedNameIsSubmittedWhileTheOldOneStaysLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.expectChange(t, ali, "false", "false", "null", "null")
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)

	a.surname(t, ali, "Raza")
	a.expectChange(t, ali, "true", "false", "null", toRaza("not_sent"))
	a.expectPasses(t, ali, "ali") // M3-12: a change that waits is no limit

	a.submit(t, ali) // the ID that was approved is enough
	a.expectChange(t, ali, "false", "true", "null", toRaza("in_review"))
	a.expectPasses(t, ali, "ali")
	if got := a.query(t, `SELECT concat_ws(' ', candidates.last_name, checks.last_name, checks.gender, checks.date_of_birth)
		FROM identity_checks AS checks JOIN candidates ON candidates.id = candidate_id WHERE status = 'pending'`); got != "Khan Raza male 2000-01-01" {
		t.Errorf("wrong copy for the officer: %s", got)
	}
	expect(t, a.send("POST", submitURL, ali, ""), http.StatusConflict, nothingToSend)

	// Meanwhile it can't be replaced or cancelled.
	expect(t, a.send("PUT", basicsURL, ali, a.basicsWith(t, "Malik")), http.StatusConflict, inReview)
	expect(t, a.send("PUT", ownURL, ali, `{"gender":"male","dateOfBirth":"2001-01-01"}`), http.StatusConflict, inReview)
	expect(t, a.send("DELETE", changeURL, ali, ""), http.StatusConflict, inReview)
	expect(t, a.send("PUT", imagesURL+"front", ali, testr2.Picture(t, 600, 400)), http.StatusConflict, inReview)
	a.surname(t, ali, "Khan") // the live name, for example with another city

	// After a rejection it can be corrected and sent again.
	a.reject(t, "details_mismatch", "verified")
	a.expectChange(t, ali, "true", "false", `"details_mismatch"`, toRaza("not_sent"))
	a.surname(t, ali, "Rizvi")
	a.submit(t, ali)
	a.expectChange(t, ali, "false", "true", "null", `{"fields":["lastName"],"firstName":"Ali","lastName":"Rizvi","status":"in_review"}`)
}

func TestTheDateOfBirthThatWaitsIsOnlyNamed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.save(t, ownURL, ali, `{"gender":"female","dateOfBirth":"2000-01-02","confirmed":true}`)
	a.expectChange(t, ali, "true", "false", "null", `{"fields":["gender","dateOfBirth"],"firstName":"Ali","lastName":"Khan","status":"not_sent"}`)
}

func TestWithAChangeANewIDCanBeSentAndTheApprovedOneStays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	expect(t, a.send("PUT", documentURL, ali, passport), http.StatusConflict, isVerified)
	a.surname(t, ali, "Raza")

	a.save(t, documentURL, ali, passport)
	expectMissing(t, a.send("POST", submitURL, ali, ""), "front")
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 600, 400))
	a.submit(t, ali)

	if n := len(a.r2.Files()); n != 4 {
		t.Errorf("expected the 3 approved images and the new one, got %d files", n)
	}
	if got := a.query(t, `SELECT string_agg(document_type, ' ' ORDER BY created_at) FROM identity_checks`); got != "national_id passport" {
		t.Errorf("wrong documents: %s", got)
	}
}

func TestAChangeCanBeCancelledBeforeItIsSent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	expect(t, a.send("DELETE", changeURL, ali, ""), http.StatusConflict, noChange)
	a.surname(t, ali, "Raza")

	expect(t, a.send("DELETE", changeURL, ali, ""), http.StatusNoContent, "")

	a.expectChange(t, ali, "false", "false", "null", "null")
	expect(t, a.send("DELETE", changeURL, ali, ""), http.StatusConflict, noChange)
	expect(t, a.send("PUT", documentURL, ali, passport), http.StatusConflict, isVerified)
}

func TestARepresentativeCancelsAChangedNameButNotADateOfBirth(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.fillIn(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	a.sendID(t, ali, ali)
	a.submit(t, ali)
	a.approveAli(t)

	a.surname(t, ali, "Raza")
	expect(t, a.send("DELETE", changeURL, farhan, ""), http.StatusNoContent, "")
	a.notices.Expect(t, "ali@example.com: There is an update to your profile.")
	if got := a.query(t, `SELECT split_part(email, '@', 1) || ' ' || action || fields::text FROM profile_history
		JOIN accounts ON accounts.id = account_id ORDER BY profile_history.created_at DESC LIMIT 1`); got != "farhan profile_changed{lastName}" {
		t.Errorf("wrong history: %s", got)
	}

	a.surname(t, ali, "Raza")
	a.save(t, ownURL, ali, `{"gender":"male","dateOfBirth":"2000-01-02","confirmed":true}`)
	expect(t, a.send("DELETE", changeURL, farhan, ""), http.StatusForbidden, onlyAliMayDoIt)
	a.exec(t, "UPDATE representative_links SET permissions = '{browse}'")
	expect(t, a.send("DELETE", changeURL, farhan, ""), http.StatusForbidden, noPermission)
	expect(t, a.send("DELETE", changeURL, ali, ""), http.StatusNoContent, "")
}

func TestARepresentativesOwnChangedNameWaitsToo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.submittedFarhan(t)
	a.decide(t, "approved")
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	own := func(canSubmit, inReview, reason, change string) {
		t.Helper()
		expect(t, a.send("GET", ownIdentityURL, farhan, ""), http.StatusOK,
			ownIdentityWith(change, canSubmit, "false", inReview, reason, "verified"))
	}
	malik := func(status string) string {
		return `{"fields":["lastName"],"firstName":"Farhan","lastName":"Malik","status":"` + status + `"}`
	}
	own("false", "false", "null", "null")
	expect(t, a.send("DELETE", ownChangeURL, farhan, ""), http.StatusConflict, noChange)

	a.save(t, ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Malik","confirmed":true}`)
	own("true", "false", "null", malik("not_sent"))
	expect(t, a.send("DELETE", ownChangeURL, farhan, ""), http.StatusNoContent, "")
	own("false", "false", "null", "null")

	a.save(t, ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Malik","confirmed":true}`)
	a.save(t, ownImagesURL+"front", farhan, testr2.Picture(t, 600, 400))
	expect(t, a.send("POST", ownSubmitURL, farhan, ""), http.StatusNoContent, "")
	own("false", "true", "null", malik("in_review"))
	expect(t, a.send("DELETE", ownChangeURL, farhan, ""), http.StatusConflict, inReview)
	if got := a.query(t, `SELECT concat_ws(' ', live.first_name, live.last_name, '/', checks.last_name) FROM identity_checks AS checks
		JOIN representatives AS live ON account_id = representative_id WHERE status = 'pending'`); got != "Farhan / Malik" {
		t.Errorf("wrong check: %s", got)
	}

	a.reject(t, "details_mismatch", "verified")
	own("true", "false", `"details_mismatch"`, malik("not_sent"))
}

func TestOnlyALoggedInPersonCancelsTheirOwnChange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.surname(t, ali, "Raza")
	omar := a.signUp(t, "omar", "candidate")

	expect(t, a.send("DELETE", changeURL, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("DELETE", ownChangeURL, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("DELETE", changeURL, omar, ""), http.StatusConflict, noProfile)
	expect(t, a.send("DELETE", ownChangeURL, ali, ""), http.StatusConflict, onlyRepresentative)
	a.expectChange(t, ali, "true", "false", "null", toRaza("not_sent"))
}

func TestTheLastTenRejectedMainPhotosAreShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.verifiedAli(t)
	a.exec(t, `INSERT INTO profile_reviews (candidate_id, kind, photo_id, status, reject_reasons, note, decided_by, decided_at)
		SELECT candidate_id, 'main_photo', photos.id, 'rejected', '{photo_not_you}', n::text, admin_users.id, '2026-12-01T10:00:00Z'::timestamptz + n * interval '1 day'
		FROM photos, admin_users, generate_series(1, 11) AS n`)
	a.exec(t, `INSERT INTO profile_reviews (candidate_id, kind, photo_id) SELECT candidate_id, 'main_photo', id FROM photos`)

	want := ""
	for _, n := range []string{"11", "10", "9", "8", "7", "6", "5", "4", "3", "2"} {
		day := map[string]string{"11": "12", "10": "11", "9": "10", "8": "09", "7": "08", "6": "07", "5": "06", "4": "05", "3": "04", "2": "03"}[n]
		want += `,{"decidedAt":"2026-12-` + day + `T10:00:00Z","field":null,"kind":"main_photo","note":"` + n + `","reasons":["photo_not_you"]}`
	}
	expect(t, a.send("GET", reviewURL, ali, ""), http.StatusOK,
		`{"canSubmit":false,"discoverable":true,"identity":{"documentExpiresOn":null,"final":false,"inReview":false,"reason":null,"status":"verified"},`+
			`"identityChange":null,"profile":{"note":null,"reasons":[],"status":"approved"},"rejectedEdits":[`+want[1:]+`]}`)
}
