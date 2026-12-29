package accounts

import (
	"net/http"
	"testing"
)

const (
	confirmIdentity = `{"errors":[{"field":"confirmed","message":"Changing this requires identity verification again."}],"message":"Please confirm this change.","statusCode":409}`

	candidateURL = "/api/v1/account/candidate"
	ownNameURL   = "/api/v1/representative"
)

// expectText checks the one text that a query finds.
func (a *app) expectText(t *testing.T, want, sql string) {
	t.Helper()
	var got string
	if err := a.pool.QueryRow(t.Context(), sql).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestAVerifiedGenderOrDateOfBirthChangesOnlyAfterAWarningAndThenWaits(t *testing.T) {
	t.Parallel()
	const saved = `SELECT concat_ws(' ', candidates.gender, candidates.date_of_birth, '/', changes.gender, changes.date_of_birth, changes.first_name)
		FROM candidates LEFT JOIN identity_changes AS changes ON changes.candidate_id = candidates.id`
	a := newApp(t)
	ali := a.signUp(t, "ali@example.com")
	a.choose(t, ali, "candidate")
	a.saveDetails(t, ali, "male", "2000-05-31")
	a.exec(t, "UPDATE candidates SET first_name = 'Ali', verification_status = 'verified'")

	expect(t, a.sendDetails(ali, "male", "2000-05-30"), http.StatusConflict, confirmIdentity)
	expect(t, a.sendDetails(ali, "female", "2000-05-31"), http.StatusConflict, confirmIdentity)
	a.expectText(t, "male 2000-05-31 /", saved)
	a.saveDetails(t, ali, "male", "2000-05-31") // the same details need no warning

	body := `{"gender":"male","dateOfBirth":"2000-05-30","confirmed":true}`
	expect(t, a.send("PUT", candidateURL, ali, body), http.StatusNoContent, "")
	a.expectText(t, "male 2000-05-31 / male 2000-05-30 Ali", saved)

	// Someone under 18 is still refused at once.
	young := `{"gender":"male","dateOfBirth":"2020-05-30","confirmed":true}`
	expect(t, a.send("PUT", candidateURL, ali, young), http.StatusBadRequest, fieldError("dateOfBirth", "You must be at least 18 to use Ejaab."))
	a.expectText(t, "male 2000-05-31 / male 2000-05-30 Ali", saved)
}

func TestAVerifiedRepresentativesNameChangesOnlyAfterAWarningAndThenWaits(t *testing.T) {
	t.Parallel()
	const saved = `SELECT concat_ws(' ', live.first_name, live.last_name, '/', changes.first_name, changes.last_name)
		FROM representatives AS live LEFT JOIN identity_changes AS changes ON representative_id = account_id`
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")
	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Ahmed"}`), http.StatusNoContent, "")
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")

	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan"}`), http.StatusConflict, confirmIdentity)
	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Ahmed"}`), http.StatusNoContent, "")
	a.expectText(t, "Farhan Ahmed /", saved)

	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Malik","confirmed":true}`), http.StatusNoContent, "")
	a.expectText(t, "Farhan Ahmed / Farhan Malik", saved)

	// The live name leaves the change alone, and the waiting one was already confirmed.
	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Ahmed"}`), http.StatusNoContent, "")
	expect(t, a.send("PUT", ownNameURL, farhan, `{"firstName":"Farhan","lastName":"Malik"}`), http.StatusNoContent, "")
	a.expectText(t, "Farhan Ahmed / Farhan Malik", saved)
}
