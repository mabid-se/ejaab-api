package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// submitRepresentative makes a representative who has just sent an ID card from Pakistan,
// and manages this candidate, if there is one. It returns the ID of the check.
func (a *api) submitRepresentative(t *testing.T, name, candidate string) string {
	t.Helper()
	a.exec(t, `WITH
		account AS (INSERT INTO accounts (email, type, country) VALUES (lower($1) || '@example.com', 'representative', 'PK') RETURNING id)
		INSERT INTO representatives (account_id, first_name, last_name, verification_status) SELECT id, $1, 'Ahmed', 'pending' FROM account`, name)
	if candidate != "" {
		a.exec(t, `INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
			SELECT $1::text::uuid, account_id, 'father', 'full_manager', ARRAY['edit_profile'] FROM representatives WHERE first_name = $2`, candidate, name)
	}
	return a.text(t, `INSERT INTO identity_checks (representative_id, first_name, last_name, document_type,
			document_country, front_file, back_file, selfie_file)
		SELECT account_id, first_name, last_name, 'national_id', 'PK', gen_random_uuid(), gen_random_uuid(), gen_random_uuid()
		FROM representatives WHERE first_name = $1 RETURNING id::text`, name)
}

// statuses lists the verification status of every candidate and representative by name.
func (a *api) statuses(t *testing.T) string {
	t.Helper()
	return a.text(t, `SELECT string_agg(first_name || ' ' || verification_status, ', ' ORDER BY first_name) FROM (
		SELECT first_name, verification_status FROM candidates
		UNION ALL SELECT first_name, verification_status FROM representatives) AS people`)
}

func TestARepresentativeIsInTheSameQueue(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	ali := a.submitCandidate(t, "Ali")
	a.submitRepresentative(t, "Farhan", a.candidateOf(t, ali))
	a.submitRepresentative(t, "Gone", "")
	a.exec(t, "UPDATE identity_checks SET created_at = '2026-12-01T10:00:00Z' WHERE id = $1", ali)
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'gone@example.com'")

	got := a.readQueue(t, bilal, "")

	if got.names() != "Ali Khan, Farhan Ahmed" || got.Meta.Total != 2 {
		t.Fatalf("wrong queue: %+v", got)
	}
	if got.Data[0].Kind != "first" || got.Data[1].Kind != "representative" {
		t.Errorf("wrong kinds: %+v", got.Data)
	}
}

func TestAnOfficerSeesNothingOfTheCandidateInARepresentativesCheck(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	candidate := a.candidateOf(t, a.submitCandidate(t, "Ali"))
	a.exec(t, "INSERT INTO photos (id, candidate_id, position) VALUES (gen_random_uuid(), $1, 1)", candidate)
	check := a.submitRepresentative(t, "Farhan", candidate)
	farhan := a.text(t, "SELECT id::text FROM accounts WHERE email = 'farhan@example.com'")

	res := a.call("GET", checksURL+"/"+check, bilal)

	var got map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	images, _ := got["images"].(map[string]any)
	for _, kind := range []string{"front", "back", "selfie"} {
		if link, _ := images[kind].(string); !strings.HasPrefix(link, "http") {
			t.Errorf("expected a link for %s, got %v", kind, images[kind])
		}
	}
	if photo, there := images["mainPhoto"]; !there || photo != nil {
		t.Errorf("expected null for the main photo, got %v", photo)
	}
	delete(got, "images")
	delete(got, "submittedAt")
	rest, _ := json.Marshal(got)
	if want := `{"candidateId":null,"current":null,"dateOfBirth":null,"document":{"country":"PK","type":"national_id"},` +
		`"firstName":"Farhan","gender":null,"id":"` + check + `","kind":"representative","lastName":"Ahmed","representativeId":"` +
		farhan + `"}`; string(rest) != want {
		t.Errorf("expected %s, got %s", want, rest)
	}
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=identity_viewed")
	if len(log.Data) != 1 {
		t.Fatalf("expected one view in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "bilal@example.com", "identity_viewed", farhan, "", "")
}

func TestAnApprovalCountsOnlyForThePersonOfTheCheck(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	ali := a.submitCandidate(t, "Ali")
	farhan := a.submitRepresentative(t, "Farhan", a.candidateOf(t, ali))

	expectJSON(t, a.approve(farhan, bilal, goodApproval), http.StatusNoContent, "")
	if got := a.statuses(t); got != "Ali pending, Farhan verified" {
		t.Errorf("wrong statuses: %s", got)
	}
	a.notices.Expect(t, "farhan@example.com: There is news about your Ejaab review.")
	log := a.readLog(t, a.logIn(t, "sana@example.com"), "?action=identity_approved")
	if len(log.Data) != 1 {
		t.Fatalf("expected one approval in the audit log, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "bilal@example.com", "identity_approved",
		a.text(t, "SELECT id::text FROM accounts WHERE email = 'farhan@example.com'"), "", "")

	other := a.submitRepresentative(t, "Omar", "")
	expectJSON(t, a.approve(ali, bilal, `{"documentNumber":"2222","noExpiry":true}`), http.StatusNoContent, "")
	if got := a.statuses(t); got != "Ali verified, Farhan verified, Omar pending" {
		t.Errorf("wrong statuses: %s", got)
	}
	a.notices.Expect(t, "ali@example.com: There is news about your Ejaab review.")
	expectError(t, a.approve(farhan, bilal, goodApproval), http.StatusConflict, "", alreadyDecided)
	expectError(t, a.approve(other, bilal, goodApproval), http.StatusConflict, "", "This document is already used by another profile.")
}

func TestARejectedRepresentativeIsNotified(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	ali := a.candidateOf(t, a.submitCandidate(t, "Ali"))
	farhan, omar := a.submitRepresentative(t, "Farhan", ali), a.submitRepresentative(t, "Omar", "")

	expectJSON(t, a.reject(farhan, bilal, "selfie_unclear"), http.StatusNoContent, "")
	a.notices.Expect(t, "farhan@example.com: There is news about your Ejaab review.") // and nothing for Ali
	expectJSON(t, a.reject(omar, bilal, "fake_document"), http.StatusNoContent, "")

	if got := a.statuses(t); got != "Ali pending, Farhan resubmission_required, Omar rejected" {
		t.Errorf("wrong statuses: %s", got)
	}
}

func TestOneDocumentCanProveACandidateAndARepresentative(t *testing.T) {
	t.Parallel()
	for name, representativeFirst := range map[string]bool{"representative first": true, "candidate first": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, bilal := newCheckAPI(t)
			first, second := a.submitRepresentative(t, "Farhan", ""), a.submitCandidate(t, "Farhan2")
			if !representativeFirst {
				first, second = second, first
			}
			expectJSON(t, a.approve(first, bilal, goodApproval), http.StatusNoContent, "")
			expectJSON(t, a.approve(second, bilal, goodApproval), http.StatusNoContent, "")

			// But not two of the same kind.
			const used = "This document is already used by another profile."
			omar := a.submitRepresentative(t, "Omar", "")
			expectError(t, a.approve(omar, bilal, goodApproval), http.StatusConflict, "", used)
			expectError(t, a.approve(a.submitCandidate(t, "Hafsa"), bilal, goodApproval), http.StatusConflict, "", used)

			// A deleted representative doesn't keep the document.
			a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'farhan@example.com'")
			expectJSON(t, a.approve(omar, bilal, goodApproval), http.StatusNoContent, "")
		})
	}
}
