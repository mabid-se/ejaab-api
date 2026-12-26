package auth

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const appleURL = "/api/v1/auth/apple"

// appleID is what a good proof from Apple says about a person.
func appleID(id, address string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "https://appleid.apple.com", "aud": "app.ejaab",
		"sub": id, "email": address, "email_verified": true,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
}

// sendApple sends a good proof with these claims.
func (a *app) sendApple(t *testing.T, claims jwt.MapClaims) *httptest.ResponseRecorder {
	t.Helper()
	return a.post(appleURL, proofBody(sign(t, a.apple.key, claims)))
}

// appleLogin logs in with Apple and returns the account ID.
func (a *app) appleLogin(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	return a.accountFrom(t, a.sendApple(t, claims))
}

func TestANewPersonSignsUpWithApple(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ sent, saved string }{
		"shared email": {"Hafsa@example.com", "hafsa@example.com"},
		"hidden email": {"x7k2p9@privaterelay.appleid.com", "x7k2p9@privaterelay.appleid.com"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)

			id := a.appleLogin(t, appleID("001.a", c.sent))

			var address string
			if err := a.pool.QueryRow(t.Context(), "SELECT email FROM accounts WHERE id = $1", id).Scan(&address); err != nil {
				t.Fatal(err)
			}
			if address != c.saved {
				t.Errorf("expected %s, got %s", c.saved, address)
			}
		})
	}
}

// Apple's documentation says that email_verified can also be sent as text.
func TestAVerifiedAppleEmailSentAsTextIsAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	claims := appleID("001.a", "hafsa@example.com")
	claims["email_verified"] = "true"

	a.appleLogin(t, claims)
}

func TestAppleOpensTheAccountMadeWithAnEmailedCode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := accountIn(t, a.login(t, "ali@example.com", a.requestCode(t, "ali@example.com")).AccessToken)

	if a.appleLogin(t, appleID("001.a", "ali@example.com")) != first {
		t.Error("apple opened another account")
	}
	a.expectAccounts(t, 1)
}

func TestAMissingOrChangedAppleEmailStillOpensTheSameAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.appleLogin(t, appleID("001.a", "ali@example.com"))
	noEmail := appleID("001.a", "")
	delete(noEmail, "email")
	delete(noEmail, "email_verified")

	for name, claims := range map[string]jwt.MapClaims{
		"no email":     noEmail,
		"new email":    appleID("001.a", "ali.new@example.com"),
		"hidden email": appleID("001.a", "x7k2p9@privaterelay.appleid.com"),
	} {
		if a.appleLogin(t, claims) != first {
			t.Errorf("%s opened another account", name)
		}
	}
	a.expectAccounts(t, 1)
}

func TestAFirstAppleLoginWithoutAVerifiedEmailNeedsACode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// with returns a good first login except for one claim. nil removes it.
	with := func(claim string, value any) jwt.MapClaims {
		claims := appleID("001.a", "bilal@example.com")
		claims[claim] = value
		if value == nil {
			delete(claims, claim)
		}
		return claims
	}

	for name, claims := range map[string]jwt.MapClaims{
		"no email":           with("email", nil),
		"empty email":        with("email", ""),
		"unverified":         with("email_verified", false),
		"unverified as text": with("email_verified", "false"),
		"verified not said":  with("email_verified", nil),
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.sendApple(t, claims), 409, "", useCode)
			a.expectAccounts(t, 0)
		})
	}
}

func TestASecondAppleAccountWithTheSameEmailIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.appleLogin(t, appleID("001.a", "ali@example.com"))

	expectError(t, a.sendApple(t, appleID("002.b", "ali@example.com")), 409, "", useCode)

	if a.appleLogin(t, appleID("001.a", "ali@example.com")) != first {
		t.Error("the first apple account lost its connection")
	}
}

func TestABadAppleProofIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// with returns a proof that is good except for one claim.
	with := func(claim string, value any) string {
		claims := appleID("001.a", "ali@example.com")
		claims[claim] = value
		return sign(t, a.apple.key, claims)
	}
	parts := strings.Split(with("aud", "app.ejaab"), ".")
	otherParts := strings.Split(with("email", "hafsa@example.com"), ".")

	for name, proof := range map[string]string{
		"missing":                "",
		"expired":                with("exp", time.Now().Add(-time.Minute).Unix()),
		"changed":                parts[0] + "." + otherParts[1] + "." + parts[2],
		"signed by someone else": sign(t, newKey(t), appleID("001.a", "ali@example.com")),
		"made for another app":   with("aud", "another-app"),
		"from another sender":    with("iss", "https://accounts.google.com"),
		"made by google":         sign(t, a.google.key, gmail("1001", "ali@gmail.com")),
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.post(appleURL, proofBody(proof)), 400, "idToken", "Apple sign-in did not work. Please try again.")
			a.expectAccounts(t, 0)
		})
	}
}

const noApple = "Apple sign-in is not available right now. Please try again or use your email."

func TestAppleKeysThatCannotBeFetchedGiveTryAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.apple.status = http.StatusInternalServerError

	expectError(t, a.sendApple(t, appleID("001.a", "ali@example.com")), 503, "", noApple)
	a.expectAccounts(t, 0)

	// It works as soon as Apple does.
	a.apple.status = http.StatusOK
	a.appleLogin(t, appleID("001.a", "ali@example.com"))
}

func TestAppleSignInThatIsNotSetUpGivesTryAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.apple.settings.ClientIDs = nil

	expectError(t, a.sendApple(t, appleID("001.a", "ali@example.com")), 503, "", noApple)

	// Google still works.
	a.googleLogin(t, gmail("1001", "ali@gmail.com"))
}

func TestSigningUpTwiceAtOnceWithAppleMakesOneAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// Many new people, because two requests don't always overlap.
	const people = 20
	for i := range people {
		person := strconv.Itoa(i)
		proof := sign(t, a.apple.key, appleID(person, "hafsa"+person+"@example.com"))

		statuses := a.together(4, appleURL, func(int) string { return proofBody(proof) })

		if statuses[http.StatusOK] != 4 {
			t.Errorf("expected every login to work, got %v", statuses)
		}
	}
	a.expectAccounts(t, people)
}

func TestAppleLoginWithADatabaseFailureGivesAServerError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.pool.Close()

	expectError(t, a.sendApple(t, appleID("001.a", "ali@example.com")), 500, "", "Something went wrong. Please try again.")
}

// This test is not parallel, because it changes the log of the whole program.
func TestAFailedAppleLoginLogsTheReasonAndNothingPrivate(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	a := newApp(t)
	proof := sign(t, a.apple.key, appleID("001.private", "hafsa@example.com"))
	a.apple.status = http.StatusBadGateway

	a.post(appleURL, proofBody(proof))

	if !strings.Contains(logs.String(), "Apple's keys were not fetched") || !strings.Contains(logs.String(), "502") {
		t.Errorf("expected the reason in the log, got %q", logs.String())
	}
	for _, private := range []string{"hafsa", "001.private", proof} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log", private)
		}
	}
}
