package verification

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// verifiedOnlyURL is a small endpoint that exists only in these tests. M5 and M6 put
	// the same check in front of invitations and messages.
	verifiedOnlyURL = "/verified-only"

	verifyFirst          = `{"errors":[],"message":"Please verify your identity first.","statusCode":403}`
	candidateVerifyFirst = `{"errors":[],"message":"The candidate must verify their identity first.","statusCode":403}`
	logInAgain           = `{"errors":[],"message":"Please log in again.","statusCode":401}`
)

// verifiedOnly answers with the account ID that it got from the check.
func verifiedOnly(w http.ResponseWriter, _ *http.Request, accountID pgtype.UUID) {
	_, _ = w.Write([]byte(accountID.String()))
}

// expectPasses checks that the endpoint behind the check runs, for the right account.
func (a *app) expectPasses(t *testing.T, token, name string) {
	t.Helper()
	id := a.query(t, "SELECT id::text FROM accounts WHERE email = $1", name+"@example.com")
	expect(t, a.send("GET", verifiedOnlyURL, token, ""), http.StatusOK, id)
}

func (a *app) expectStopped(t *testing.T, token, message string) {
	t.Helper()
	expect(t, a.send("GET", verifiedOnlyURL, token, ""), http.StatusForbidden, message)
}

const (
	setCandidate      = "UPDATE candidates SET verification_status = $1"
	setRepresentative = "UPDATE representatives SET verification_status = $1"
)

var notYetVerified = []string{"not_submitted", "pending", "resubmission_required", "rejected", "expired"}

func TestOnlyAVerifiedCandidatePasses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	// Each change counts from the next request, in both directions.
	for _, status := range notYetVerified {
		a.exec(t, setCandidate, status)
		a.expectStopped(t, ali, verifyFirst)
		a.exec(t, setCandidate, "verified")
		a.expectPasses(t, ali, "ali")
	}
}

func TestTheProfileApprovalMakesNoDifference(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.exec(t, setCandidate, "verified")
	for _, status := range []string{"draft", "pending", "rejected"} {
		a.exec(t, "UPDATE candidates SET approval_status = $1", status)
		a.expectPasses(t, ali, "ali")
	}
}

func TestARepresentativeAndTheCandidateMustBothBeVerified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	a.expectStopped(t, farhan, verifyFirst) // when neither is, they can start with themselves

	a.exec(t, setCandidate, "verified")
	for _, status := range notYetVerified {
		a.exec(t, setRepresentative, status)
		a.expectStopped(t, farhan, verifyFirst)
	}
	a.exec(t, setRepresentative, "verified")
	a.expectPasses(t, farhan, "farhan")
	for _, status := range notYetVerified {
		a.exec(t, setCandidate, status)
		a.expectStopped(t, farhan, candidateVerifyFirst)
	}
}

func TestAnUnverifiedRepresentativeDoesNotStopTheCandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, joinAli)
	a.exec(t, setCandidate, "verified")

	a.expectPasses(t, ali, "ali")
	a.expectStopped(t, farhan, verifyFirst)
}

func TestSomeoneWithoutDetailsOrALoginDoesNotPass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.signUp(t, "hafsa", "candidate")
	a.expectStopped(t, hafsa, verifyFirst)
	a.expectStopped(t, a.signUp(t, "bilal", "representative"), verifyFirst)
	a.exec(t, "UPDATE accounts SET type = NULL")
	a.expectStopped(t, hafsa, verifyFirst)

	expect(t, a.send("GET", verifiedOnlyURL, "", ""), http.StatusUnauthorized, logInAgain)
	a.exec(t, "UPDATE accounts SET deleted_at = now()")
	expect(t, a.send("GET", verifiedOnlyURL, hafsa, ""), http.StatusUnauthorized, logInAgain)
}

func TestTheCheckStopsEveryoneWhenTheDatabaseFails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.exec(t, setCandidate, "verified")
	a.pool.Close()
	if res := a.send("GET", verifiedOnlyURL, ali, ""); res.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d %s", res.Code, res.Body)
	}
}
