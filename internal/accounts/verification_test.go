package accounts

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// expectNeeded checks who still has to verify, as the app sees it.
func (a *app) expectNeeded(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", "/api/v1/account", token, "")
	var body struct{ VerificationNeeded []string }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != http.StatusOK {
		t.Fatalf("unexpected answer %d %s", res.Code, res.Body)
	}
	// Nobody must be an empty list, never null.
	if body.VerificationNeeded == nil || !slices.Equal(body.VerificationNeeded, want) {
		t.Errorf("expected %v, got %s", want, res.Body)
	}
}

func TestACandidateSeesWhetherTheyMustVerify(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	a.expectNeeded(t, hafsa, "candidate")

	a.exec(t, "UPDATE candidates SET verification_status = 'pending'")
	a.expectNeeded(t, hafsa, "candidate")
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
	a.expectNeeded(t, hafsa)
	a.exec(t, "UPDATE candidates SET verification_status = 'expired'")
	a.expectNeeded(t, hafsa, "candidate")
}

func TestARepresentativeSeesWhoMustVerify(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	bilal := a.representative(t, "bilal@example.com") // has no candidate
	a.expectNeeded(t, farhan, "candidate", "representative")
	a.expectNeeded(t, bilal, "representative")

	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.expectNeeded(t, farhan, "candidate")
	a.expectNeeded(t, bilal)

	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
	a.expectNeeded(t, farhan)
	a.exec(t, "UPDATE representatives SET verification_status = 'rejected'")
	a.expectNeeded(t, farhan, "representative")
}

func TestACandidateWhomTheRepresentativeCannotOpenDoesNotCount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")

	a.exec(t, "UPDATE representative_links SET status = 'waiting'") // the candidate has not confirmed them
	a.expectNeeded(t, farhan)
	a.exec(t, "UPDATE representative_links SET status = 'active'")
	a.expectNeeded(t, farhan, "candidate")
	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")
	a.expectNeeded(t, farhan)
}
