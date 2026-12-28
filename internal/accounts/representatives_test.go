package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	nameURL  = "/api/v1/representative"
	draftURL = "/api/v1/representative/candidate"

	nameProblem        = "Please enter a name of up to 50 letters."
	onlyRepresentative = `{"errors":[],"message":"Only a representative can do this.","statusCode":409}`
	nameFirst          = `{"errors":[],"message":"Please add your own name first.","statusCode":409}`
	alreadyManages     = `{"errors":[],"message":"You already manage a profile.","statusCode":409}`
	onlyCandidateNow   = `{"errors":[],"message":"Only the candidate can do this now.","statusCode":409}`
	noProfile          = `{"errors":[],"message":"There is no profile yet.","statusCode":409}`
	everyPermission    = `["edit_profile","upload_photos","browse","shortlist","send_invitations","send_messages","read_conversations"]`
	noCandidateYet     = `{"candidate":null,"firstName":"Farhan","lastName":"Ahmed"}`
	aliAsSon           = `{"candidate":{"consentStatus":"waiting","firstName":"Ali","permissions":` + everyPermission + `,"relationship":"father","role":"full_manager","status":"active"},"firstName":"Farhan","lastName":"Ahmed"}`
)

// draft writes a request for Ali's draft that is right, with some answers changed.
func draft(changes map[string]any) string {
	body := map[string]any{"firstName": "Ali", "lastName": "Ahmed", "gender": "male",
		"dateOfBirth": "2001-03-15", "country": "PK", "relationship": "father"}
	for field, value := range changes {
		body[field] = value
	}
	text, _ := json.Marshal(body) // simple values like these always work
	return string(text)
}

// representative signs up a representative called Farhan Ahmed.
func (a *app) representative(t *testing.T, email string) string {
	t.Helper()
	token := a.signUp(t, email)
	a.choose(t, token, "representative")
	expect(t, a.send("PUT", nameURL, token, `{"firstName":"Farhan","lastName":"Ahmed"}`), http.StatusNoContent, "")
	return token
}

// withDraft signs up a representative who has made Ali's draft.
func (a *app) withDraft(t *testing.T, email string) string {
	t.Helper()
	token := a.representative(t, email)
	expect(t, a.send("POST", draftURL, token, draft(nil)), http.StatusCreated, "")
	return token
}

// expectRepresentative checks the "representative" part of an account, written as JSON.
// Nobody is verified in these tests, and a candidate counts only while the access is active.
func (a *app) expectRepresentative(t *testing.T, token, want string) {
	t.Helper()
	needed := `["representative"]`
	if strings.Contains(want, `"status":"active"`) {
		needed = `["candidate","representative"]`
	}
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK,
		`{"analyticsConsent":null,"candidate":null,"country":null,"representative":`+want+`,"type":"representative","verificationNeeded":`+needed+`}`)
}

// expectCount checks how many rows a query counts.
func (a *app) expectCount(t *testing.T, want int, sql string) {
	t.Helper()
	var got int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM "+sql).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("expected %d %s, got %d", want, sql, got)
	}
}

// joins makes Ali agree to the draft of this representative, with a new account.
func (a *app) joins(t *testing.T, representative, email string) (token string) {
	t.Helper()
	token = a.signUp(t, email)
	link := a.link(t, representative)
	expect(t, a.send("POST", acceptURL, token, agree(link)), http.StatusNoContent, "")
	return token
}

func TestARepresentativeSavesAndChangesTheirName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan@example.com")
	a.choose(t, farhan, "representative")
	a.expectRepresentative(t, farhan, "null")

	expect(t, a.send("PUT", nameURL, farhan, `{"firstName":" Farhan ","lastName":"Ahmed"}`), http.StatusNoContent, "")
	a.expectRepresentative(t, farhan, noCandidateYet)

	expect(t, a.send("PUT", nameURL, farhan, `{"firstName":"Bilal","lastName":null}`), http.StatusNoContent, "")
	a.expectRepresentative(t, farhan, `{"candidate":null,"firstName":"Bilal","lastName":null}`)

	expect(t, a.send("PUT", nameURL, farhan, `{"firstName":"  "}`), http.StatusBadRequest, fieldError("firstName", nameProblem))
	expect(t, a.send("PUT", nameURL, farhan, `{"firstName":"Bilal","lastName":"a@b"}`), http.StatusBadRequest, fieldError("lastName", nameProblem))
	a.expectRepresentative(t, farhan, `{"candidate":null,"firstName":"Bilal","lastName":null}`)
}

func TestARepresentativeMakesADraftAndIsItsFullManager(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	farhan := a.withDraft(t, "farhan@example.com")

	a.expectRepresentative(t, farhan, aliAsSon)
	a.expectCount(t, 1, `candidates WHERE account_id IS NULL AND first_name = 'Ali' AND last_name = 'Ahmed'
		AND gender = 'male' AND date_of_birth = '2001-03-15' AND country = 'PK'`)
}

func TestADraftNeedsRightAnswersAnAdultAndAnOpenCountry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")
	seventeen := time.Now().UTC().AddDate(-17, 0, 0).Format(time.DateOnly)

	for _, c := range []struct {
		field   string
		value   any
		message string
	}{
		{"firstName", nil, nameProblem},
		{"firstName", "Ali1", nameProblem},
		{"lastName", strings.Repeat("a", 51), nameProblem},
		{"gender", "other", "Please choose male or female."},
		{"gender", nil, "Please choose male or female."},
		{"dateOfBirth", nil, badDate},
		{"dateOfBirth", seventeen, tooYoung},
		{"country", nil, "Please choose your country."},
		{"country", "GB", countryNotOpen},
		{"relationship", nil, "Please choose one of the options."},
		{"relationship", "matchmaker", "Please choose one of the options."},
	} {
		expect(t, a.send("POST", draftURL, farhan, draft(map[string]any{c.field: c.value})), http.StatusBadRequest, fieldError(c.field, c.message))
	}

	a.expectRepresentative(t, farhan, noCandidateYet)
	a.expectCount(t, 0, "candidates")
}

func TestEveryRelationshipCanBeChosen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")

	for _, relationship := range []string{"father", "mother", "brother", "sister", "uncle", "aunt", "grandparent",
		"guardian", "other_relative", "friend"} {
		expect(t, a.send("POST", draftURL, farhan, draft(map[string]any{"relationship": relationship, "lastName": nil})), http.StatusCreated, "")
		expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")
	}
}

func TestADraftNeedsTheRepresentativesOwnNameFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.signUp(t, "farhan@example.com")
	a.choose(t, farhan, "representative")

	expect(t, a.send("POST", draftURL, farhan, draft(nil)), http.StatusConflict, nameFirst)

	a.expectCount(t, 0, "candidates")
}

func TestARepresentativeManagesOneProfileAtATime(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")

	expect(t, a.send("POST", draftURL, farhan, draft(map[string]any{"firstName": "Omar"})), http.StatusConflict, alreadyManages)

	a.expectRepresentative(t, farhan, aliAsSon)
	a.expectCount(t, 1, "candidates")
}

func TestOfTwoDraftsAtTheSameMomentOnlyOneIsMade(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")

	for range 10 {
		var answers [2]*httptest.ResponseRecorder
		var both sync.WaitGroup
		for i := range answers {
			both.Go(func() { answers[i] = a.send("POST", draftURL, farhan, draft(nil)) })
		}
		both.Wait()

		if answers[0].Code != http.StatusCreated {
			answers[0], answers[1] = answers[1], answers[0]
		}
		expect(t, answers[0], http.StatusCreated, "")
		expect(t, answers[1], http.StatusConflict, alreadyManages)
		a.expectCount(t, 1, "candidates WHERE deleted_at IS NULL")
		expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")
	}
}

func TestMistakesInADraftCanBeCorrected(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	bilal := a.withDraft(t, "bilal@example.com") // his draft must not change

	expect(t, a.send("PATCH", draftURL, farhan, `{"relationship":"uncle"}`), http.StatusNoContent, "")
	a.expectRepresentative(t, farhan, strings.Replace(aliAsSon, "father", "uncle", 1))
	expect(t, a.send("PATCH", draftURL, farhan, `{"dateOfBirth":"2000-05-31"}`), http.StatusNoContent, "")
	a.expectCount(t, 1, "candidates WHERE gender = 'male' AND date_of_birth = '2000-05-31'")
	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"female"}`), http.StatusNoContent, "")
	a.expectCount(t, 1, "candidates WHERE gender = 'female' AND date_of_birth = '2000-05-31'")

	a.expectRepresentative(t, bilal, aliAsSon)
	a.expectCount(t, 1, "candidates WHERE gender = 'male' AND date_of_birth = '2001-03-15'")
}

func TestACorrectedGenderRemovesAnswersThatNoLongerFit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	if _, err := a.pool.Exec(t.Context(), "UPDATE candidates SET beard = true"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, unnest(ARRAY['hijab', 'smoking']), 'preferred', ARRAY['neither'] FROM candidates`); err != nil {
		t.Fatal(err)
	}

	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"male"}`), http.StatusNoContent, "") // nothing is corrected
	a.expectCount(t, 1, "candidates WHERE beard")
	a.expectCount(t, 2, "preferences")

	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"female"}`), http.StatusNoContent, "")
	a.expectCount(t, 1, "candidates WHERE beard IS NULL")
	a.expectCount(t, 1, "preferences")
	a.expectCount(t, 0, "preferences WHERE field = 'hijab'")
}

func TestAWrongCorrectionChangesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")

	for _, c := range []struct{ body, field, message string }{
		{`{"gender":"","relationship":"uncle"}`, "gender", "Please choose male or female."},
		{`{"dateOfBirth":"31/05/2000","gender":"female"}`, "dateOfBirth", badDate},
		{`{"dateOfBirth":"` + time.Now().UTC().AddDate(-17, 0, 0).Format(time.DateOnly) + `"}`, "dateOfBirth", tooYoung},
		{`{"relationship":"son","gender":"female"}`, "relationship", "Please choose one of the options."},
	} {
		expect(t, a.send("PATCH", draftURL, farhan, c.body), http.StatusBadRequest, fieldError(c.field, c.message))
	}

	a.expectRepresentative(t, farhan, aliAsSon)
	a.expectCount(t, 1, "candidates WHERE gender = 'male' AND date_of_birth = '2001-03-15'")
}

func TestACancelledDraftIsHiddenAndANewOneCanStart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	bilal := a.withDraft(t, "bilal@example.com")

	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")

	a.expectRepresentative(t, farhan, noCandidateYet)
	a.expectRepresentative(t, bilal, aliAsSon)
	a.expectCount(t, 1, "candidates WHERE deleted_at IS NOT NULL") // kept for 1 year
	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusConflict, noProfile)
	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"female"}`), http.StatusConflict, noProfile)

	expect(t, a.send("POST", draftURL, farhan, draft(map[string]any{"firstName": "Omar"})), http.StatusCreated, "")
	a.expectRepresentative(t, farhan, strings.Replace(aliAsSon, "Ali", "Omar", 1))
}

func TestAfterTheCandidateJoinedOnlyTheyCorrectOrDelete(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	ali := a.joins(t, farhan, "ali@example.com")

	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusConflict, onlyCandidateNow)
	expect(t, a.send("PATCH", draftURL, farhan, `{"dateOfBirth":"1999-01-01"}`), http.StatusConflict, onlyCandidateNow)
	expect(t, a.send("PATCH", draftURL, farhan, `{"relationship":"uncle"}`), http.StatusConflict, onlyCandidateNow)

	a.expectJoined(t, ali, "2001-03-15")
	a.expectRepresentative(t, farhan, strings.Replace(aliAsSon, "waiting", "selfie_needed", 1))
	a.saveDetails(t, ali, "male", "2001-03-16")
	a.expectJoined(t, ali, "2001-03-16")
}

func TestOnlyARepresentativeUsesTheseAddresses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	requests := []struct{ method, url, body string }{
		{"PUT", nameURL, `{"firstName":"Hafsa"}`},
		{"POST", draftURL, draft(nil)},
		{"PATCH", draftURL, `{"gender":"female"}`},
		{"DELETE", draftURL, ""},
	}

	sendAll := func(token string, status int, want string) {
		t.Helper()
		for _, request := range requests {
			expect(t, a.send(request.method, request.url, token, request.body), status, want)
		}
	}
	sendAll("", http.StatusUnauthorized, logInAgain)
	sendAll(hafsa, http.StatusConflict, onlyRepresentative) // no type yet
	a.choose(t, hafsa, "candidate")
	sendAll(hafsa, http.StatusConflict, onlyRepresentative)
	a.expectCount(t, 0, "representatives")
	a.expectCount(t, 0, "candidates")

	farhan := a.withDraft(t, "farhan@example.com")
	if _, err := a.pool.Exec(t.Context(), "UPDATE accounts SET deleted_at = now()"); err != nil {
		t.Fatal(err)
	}
	sendAll(farhan, http.StatusUnauthorized, logInAgain)
	a.expectCount(t, 1, "candidates WHERE gender = 'male' AND deleted_at IS NULL")

	a.pool.Close()
	sendAll(farhan, http.StatusInternalServerError, serverError)
}

func TestARepresentativeWithANameCannotBecomeACandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")

	expect(t, a.send("PUT", "/api/v1/account/type", farhan, `{"type":"candidate"}`), http.StatusConflict,
		`{"errors":[],"message":"You can't change this after adding your details.","statusCode":409}`)
	a.choose(t, farhan, "representative") // the same again is still a success

	a.expectRepresentative(t, farhan, noCandidateYet)
}
