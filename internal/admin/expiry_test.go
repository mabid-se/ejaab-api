package admin

import (
	"encoding/json"
	"net/http"
	"testing"
)

// renewDocument makes a verified candidate with an approved profile who has sent a new ID
// card. The old one expires after this many days. It returns the ID of the new check.
func (a *api) renewDocument(t *testing.T, name string, days int) string {
	t.Helper()
	first := a.submitCandidate(t, name)
	a.verify(t, first)
	a.exec(t, "UPDATE candidates SET approval_status = 'approved' WHERE id = $1", a.candidateOf(t, first))
	a.exec(t, "UPDATE identity_checks SET expires_on = (now() AT TIME ZONE 'UTC')::date + $2::int WHERE id = $1", first, days)
	return a.text(t, `INSERT INTO identity_checks (candidate_id, first_name, last_name, gender, date_of_birth, document_type,
			document_country, front_file, back_file, selfie_file, created_at)
		SELECT candidate_id, first_name, last_name, gender, date_of_birth, document_type, document_country, gen_random_uuid(),
			gen_random_uuid(), selfie_file, created_at + interval '1 second' FROM identity_checks WHERE id = $1 RETURNING id::text`, first)
}

// AC-4
func TestAnApprovedNewDocumentMakesTheProfileDiscoverableAgain(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	check := a.renewDocument(t, "Hafsa", -1)
	a.exec(t, "UPDATE candidates SET verification_status = 'expired'")
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 1 || got.Data[0].Kind != "expiry" {
		t.Errorf("wrong queue: %+v", got)
	}
	var got struct{ Kind string }
	res := a.call("GET", checksURL+"/"+check, bilal)
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.Kind != "expiry" {
		t.Errorf("wrong check: %d %s", res.Code, res.Body)
	}

	expectJSON(t, a.approve(check, bilal, goodApproval), http.StatusNoContent, "")

	a.expectStatus(t, check, "approved verified")
	if n := a.count(t, "SELECT count(*) FROM discoverable_candidates"); n != 1 {
		t.Error("expected the profile to be discoverable")
	}
	if n := a.count(t, "SELECT count(*) FROM profile_reviews"); n != 0 {
		t.Error("expected no new profile review")
	}
}

// AC-5
func TestARejectedNewDocument(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		days         int
		reason, want string
	}{
		"while the old one is valid":     {0, "document_unclear", "rejected verified"},
		"after the old one expired":      {-1, "document_unclear", "rejected expired"},
		"for good while it is valid":     {0, "fake_document", "rejected rejected"},
		"for good after the old expired": {-1, "fake_document", "rejected rejected"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, bilal := newCheckAPI(t)
			check := a.renewDocument(t, "Hafsa", c.days)
			expectJSON(t, a.reject(check, bilal, c.reason), http.StatusNoContent, "")
			a.expectStatus(t, check, c.want)
		})
	}
}

// AC-8
func TestARejectedNewDocumentOfARepresentativeExpiresToo(t *testing.T) {
	t.Parallel()
	a, bilal := newCheckAPI(t)
	first := a.submitRepresentative(t, "Farhan", "")
	expectJSON(t, a.approve(first, bilal, goodApproval), http.StatusNoContent, "")
	a.exec(t, "UPDATE identity_checks SET expires_on = '2020-01-01'")
	check := a.text(t, `INSERT INTO identity_checks (representative_id, first_name, document_type, document_country, front_file, back_file, selfie_file)
		SELECT representative_id, first_name, document_type, document_country, gen_random_uuid(), back_file, selfie_file
		FROM identity_checks RETURNING id::text`)
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 1 || got.Data[0].Kind != "expiry" {
		t.Errorf("wrong queue: %+v", got)
	}
	expectJSON(t, a.reject(check, bilal, "document_unclear"), http.StatusNoContent, "")
	if got := a.text(t, "SELECT verification_status FROM representatives"); got != "expired" {
		t.Errorf("expected expired, got %s", got)
	}
}
