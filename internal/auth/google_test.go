package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const googleURL = "/api/v1/auth/google"

// fakeProvider publishes a public key like Google and Apple do, and signs proofs
// with it.
type fakeProvider struct {
	settings *Provider
	key      *rsa.PrivateKey
	status   int    // what the key server answers
	keyType  string // RSA, the only type we can use
	cache    string // the Cache-Control header it sends
	age      string // the Age header it sends
	fetches  atomic.Int32
}

// newFakeProvider makes these settings use a fake key server.
func newFakeProvider(t *testing.T, settings *Provider) *fakeProvider {
	t.Helper()
	g := &fakeProvider{settings: settings, key: newKey(t), status: http.StatusOK, keyType: "RSA", cache: "public, max-age=3600"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.fetches.Add(1)
		w.Header().Set("Cache-Control", g.cache)
		w.Header().Set("Age", g.age)
		w.WriteHeader(g.status)
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "key-1", "kty": g.keyType, "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(g.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(g.key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(server.Close)
	settings.KeysURL = server.URL
	return g
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// gmail is what a good proof says about a person with a Gmail address.
func gmail(googleID, address string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "https://accounts.google.com", "aud": "ejaab-web",
		"sub": googleID, "email": address, "email_verified": true,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
}

// sign turns claims into a proof, signed with the given key.
func sign(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "key-1"
	proof, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return proof
}

func proofBody(proof string) string {
	return `{"idToken":"` + proof + `"}`
}

// sendGoogle sends a good proof with these claims.
func (a *app) sendGoogle(t *testing.T, claims jwt.MapClaims) *httptest.ResponseRecorder {
	t.Helper()
	return a.post(googleURL, proofBody(sign(t, a.google.key, claims)))
}

// googleLogin logs in with Google and returns the account ID.
func (a *app) googleLogin(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	return a.accountFrom(t, a.sendGoogle(t, claims))
}

// accountFrom checks that a login worked and returns the account ID.
func (a *app) accountFrom(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	var got tokens
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	id := accountIn(t, got.AccessToken)
	if accountIn(t, a.refresh(t, got.RefreshToken)) != id {
		t.Error("the refresh token is for another account")
	}
	return id
}

// expectAccounts checks how many accounts exist.
func (a *app) expectAccounts(t *testing.T, want int) {
	t.Helper()
	var got int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM accounts").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("expected %d accounts, got %d", want, got)
	}
}

func TestANewPersonSignsUpWithGoogle(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	id := a.googleLogin(t, gmail("1001", "Hafsa@gmail.com"))

	var address string
	if err := a.pool.QueryRow(t.Context(), "SELECT email FROM accounts WHERE id = $1", id).Scan(&address); err != nil {
		t.Fatal(err)
	}
	if address != "hafsa@gmail.com" {
		t.Errorf("expected hafsa@gmail.com, got %s", address)
	}
}

func TestGoogleOpensTheAccountMadeWithAnEmailedCode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := accountIn(t, a.login(t, "ali@gmail.com", a.requestCode(t, "ali@gmail.com")).AccessToken)

	if a.googleLogin(t, gmail("1001", "ali@gmail.com")) != first {
		t.Error("google opened another account")
	}

	// The emailed code still works too.
	a.exec(t, "UPDATE login_codes SET created_at = created_at - interval '2 minutes'")
	if accountIn(t, a.login(t, "ali@gmail.com", a.requestCode(t, "ali@gmail.com")).AccessToken) != first {
		t.Error("the emailed code opened another account")
	}
	a.expectAccounts(t, 1)
}

func TestAChangedGoogleEmailStillOpensTheSameAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.googleLogin(t, gmail("1001", "ali@gmail.com"))

	for _, address := range []string{"ali.new@gmail.com", "ali@yahoo.com"} {
		if a.googleLogin(t, gmail("1001", address)) != first {
			t.Errorf("%s opened another account", address)
		}
	}
	a.expectAccounts(t, 1)
}

const badProof = "Google sign-in did not work. Please try again."

func TestABadGoogleProofIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// with returns a proof that is good except for one claim. nil removes it.
	with := func(claim string, value any) string {
		claims := gmail("1001", "ali@gmail.com")
		claims[claim] = value
		if value == nil {
			delete(claims, claim)
		}
		return sign(t, a.google.key, claims)
	}
	good := with("aud", "ejaab-web")
	other := with("email", "hafsa@gmail.com")
	parts, otherParts := strings.Split(good, "."), strings.Split(other, ".")
	// Signed with the public key as if it were a shared secret: a known trick.
	shared := jwt.NewWithClaims(jwt.SigningMethodHS256, gmail("1001", "ali@gmail.com"))
	shared.Header["kid"] = "key-1"
	trick, err := shared.SignedString(a.google.key.N.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, gmail("1001", "ali@gmail.com")).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}

	for name, proof := range map[string]string{
		"missing":                "",
		"not a proof":            "hello",
		"expired":                with("exp", time.Now().Add(-time.Minute).Unix()),
		"without an expiry time": with("exp", nil),
		"changed":                parts[0] + "." + otherParts[1] + "." + parts[2],
		"signed by someone else": sign(t, newKey(t), gmail("1001", "ali@gmail.com")),
		"signed as a secret":     trick,
		"not signed":             unsigned,
		"made for another app":   with("aud", "another-app"),
		"made for no app":        with("aud", nil),
		"from another sender":    with("iss", "https://accounts.example.com"),
		"without a person":       with("sub", nil),
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.post(googleURL, proofBody(proof)), 400, "idToken", badProof)
			a.expectAccounts(t, 0)
		})
	}
}

func TestBothAppIDsAndBothGoogleNamesAreAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	claims := gmail("1001", "ali@gmail.com")
	claims["aud"], claims["iss"] = "ejaab-ios", "accounts.google.com"

	a.googleLogin(t, claims)
}

const useCode = "Please log in with a code sent to your email instead."

func TestAnEmailThatGoogleDoesNotControlNeedsACode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	unverified := gmail("1001", "bilal@gmail.com")
	unverified["email_verified"] = false
	unverifiedCompany := gmail("1001", "bilal@company.example")
	unverifiedCompany["hd"], unverifiedCompany["email_verified"] = "company.example", false
	noEmail := gmail("1001", "")

	for name, claims := range map[string]jwt.MapClaims{
		"yahoo":              gmail("1001", "bilal@yahoo.com"),
		"looks like gmail":   gmail("1001", "bilal@notgmail.com"),
		"gmail in the name":  gmail("1001", "bilal@gmail.com.example"),
		"unverified":         unverified,
		"unverified company": unverifiedCompany,
		"no email":           noEmail,
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.sendGoogle(t, claims), 409, "", useCode)
			a.expectAccounts(t, 0)
		})
	}
}

func TestACompanyGoogleAccountIsAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	claims := gmail("1001", "bilal@company.example")
	claims["hd"] = "company.example"

	a.googleLogin(t, claims)
}

func TestASecondGoogleAccountWithTheSameEmailIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.googleLogin(t, gmail("1001", "ali@gmail.com"))

	expectError(t, a.sendGoogle(t, gmail("2002", "ali@gmail.com")), 409, "", useCode)

	if a.googleLogin(t, gmail("1001", "ali@gmail.com")) != first {
		t.Error("the first google account lost its connection")
	}
}

const noGoogle = "Google sign-in is not available right now. Please try again or use your email."

func TestGoogleKeysThatCannotBeFetchedGiveTryAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.google.status = http.StatusInternalServerError
	expectError(t, a.sendGoogle(t, gmail("1001", "ali@gmail.com")), 503, "", noGoogle)
	a.google.status, a.google.keyType = http.StatusOK, "unknown"
	expectError(t, a.sendGoogle(t, gmail("1001", "ali@gmail.com")), 503, "", noGoogle)
	a.expectAccounts(t, 0)

	// It works as soon as Google does.
	a.google.keyType = "RSA"
	a.googleLogin(t, gmail("1001", "ali@gmail.com"))
}

func TestGoogleSignInThatIsNotSetUpGivesTryAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.google.settings.ClientIDs = nil

	expectError(t, a.sendGoogle(t, gmail("1001", "ali@gmail.com")), 503, "", noGoogle)

	a.login(t, "ali@gmail.com", a.requestCode(t, "ali@gmail.com"))
}

func TestGoogleKeysAreKeptAsLongAsGoogleAllows(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cache, age string
		fetches    int32
	}{
		"an hour":          {"public, max-age=3600, must-revalidate", "20", 1},
		"an hour, all old": {"public, max-age=3600", "3600", 2},
		"no time":          {"public, max-age=0", "", 2},
		"not said":         {"", "", 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.google.cache, a.google.age = c.cache, c.age

			a.googleLogin(t, gmail("1001", "ali@gmail.com"))
			a.googleLogin(t, gmail("1001", "ali@gmail.com"))

			if got := a.google.fetches.Load(); got != c.fetches {
				t.Errorf("expected %d fetches, got %d", c.fetches, got)
			}
		})
	}
}

func TestSigningUpTwiceAtOnceWithGoogleMakesOneAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// Many new people, because two requests don't always overlap.
	const people = 20
	for i := range people {
		person := strconv.Itoa(i)
		proof := sign(t, a.google.key, gmail(person, "hafsa"+person+"@gmail.com"))

		statuses := a.together(4, googleURL, func(int) string { return proofBody(proof) })

		if statuses[http.StatusOK] != 4 {
			t.Errorf("expected every login to work, got %v", statuses)
		}
	}
	a.expectAccounts(t, people)
}

func TestGoogleLoginWithADatabaseFailureGivesAServerError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.pool.Close()

	expectError(t, a.sendGoogle(t, gmail("1001", "ali@gmail.com")), 500, "", "Something went wrong. Please try again.")
}
