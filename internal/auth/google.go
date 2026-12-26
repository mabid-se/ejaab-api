package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// GoogleKeysURL is where Google publishes its public keys.
const GoogleKeysURL = "https://www.googleapis.com/oauth2/v3/certs"

var (
	errBadProof = errors.New("the proof was refused")
	errUseCode  = errors.New("this person must use an emailed code")
)

// googleIssuers are the two names that Google signs with.
var googleIssuers = []string{"https://accounts.google.com", "accounts.google.com"}

// keysClient gives up after 10 seconds, so a silent Google can't keep the user
// waiting.
var keysClient = &http.Client{Timeout: 10 * time.Second}

// Google checks the signed proofs ("ID tokens") that Google gives our app.
//
// Google signs with a private key that only it has. Its public keys can check a
// signature but can't make one, so anyone may download them.
type Google struct {
	KeysURL   string   // GoogleKeysURL, or a fake server in tests
	ClientIDs []string // our app's IDs at Google. Empty: Google sign-in is off

	// Go idea: requests run at the same time. A "mutex" lets one of them at a
	// time read or change the fields below.
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey // by the name Google gives each key
	keysUntil time.Time                 // when they must be fetched again
}

// googleClaims is what a proof says about the person.
//
// Go idea: the text after a field, called a "tag", gives its name in JSON.
type googleClaims struct {
	jwt.RegisteredClaims        // Subject is Google's fixed number for the person
	Email                string `json:"email"`
	EmailVerified        bool   `json:"email_verified"`
	CompanyDomain        string `json:"hd"` // only for Google Workspace accounts
}

// LogInWithGoogle answers POST /api/v1/auth/google.
func (s Service) LogInWithGoogle(w http.ResponseWriter, r *http.Request) {
	var body struct{ IDToken string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.IDToken == "" {
		writeBadProof(w)
		return
	}

	claims, err := s.Google.check(r.Context(), body.IDToken)
	if errors.Is(err, errBadProof) {
		writeBadProof(w)
		return
	}
	if err != nil {
		slog.Error("google sign-in not available", "error", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "Google sign-in is not available right now. Please try again or use your email.")
		return
	}

	access, refresh, err := s.googleLogin(r.Context(), claims)
	if errors.Is(err, errUseCode) {
		httpx.WriteError(w, http.StatusConflict, "Please log in with a code sent to your email instead.")
		return
	}
	if err != nil {
		httpx.WriteServerError(w, "google login failed", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

// writeBadProof refuses a proof without saying why.
func writeBadProof(w http.ResponseWriter) {
	httpx.WriteFieldError(w, "idToken", "Google sign-in did not work. Please try again.")
}

// check returns what the proof says, or errBadProof if it can't be trusted. Any
// other error means that no proof can be checked now.
func (g *Google) check(ctx context.Context, proof string) (googleClaims, error) {
	var claims googleClaims
	if len(g.ClientIDs) == 0 {
		return claims, errors.New("GOOGLE_CLIENT_IDS is not set")
	}
	keys, err := g.publicKeys(ctx)
	if err != nil {
		return claims, err
	}

	findKey := func(token *jwt.Token) (any, error) {
		id, _ := token.Header["kid"].(string)
		if key := keys[id]; key != nil {
			return key, nil
		}
		return nil, errBadProof
	}
	// This checks the signature, the expiry time and that the proof was made for
	// our app and not for another one.
	_, err = jwt.ParseWithClaims(proof, &claims, findKey,
		jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired(), jwt.WithAudience(g.ClientIDs...))
	if err != nil || !slices.Contains(googleIssuers, claims.Issuer) || claims.Subject == "" {
		return claims, errBadProof
	}
	return claims, nil
}

// publicKeys returns Google's public keys, and fetches them if it must.
func (g *Google) publicKeys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	g.mu.Lock()
	keys, until := g.keys, g.keysUntil
	g.mu.Unlock()
	if time.Now().Before(until) {
		return keys, nil
	}

	// The lock is open while fetching, so a slow Google doesn't make requests
	// queue up. Two requests may both fetch, which does no harm.
	keys, keep, err := fetchKeys(ctx, g.KeysURL)
	if err != nil {
		return nil, fmt.Errorf("google's keys were not fetched: %w", err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.keys, g.keysUntil = keys, time.Now().Add(keep)
	return keys, nil
}

var maxAge = regexp.MustCompile(`max-age=([0-9]+)`)

// fetchKeys downloads public keys and says how long they may be kept.
func fetchKeys(ctx context.Context, url string) (map[string]*rsa.PublicKey, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, 0, err
	}
	res, err := keysClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("the key server answered %d", res.StatusCode)
	}

	// An RSA public key is two numbers, n and e, sent as base64 text.
	var body struct {
		Keys []struct{ Kid, Kty, N, E string }
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, 0, err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, key := range body.Keys {
		n, errN := base64.RawURLEncoding.DecodeString(key.N)
		e, errE := base64.RawURLEncoding.DecodeString(key.E)
		if key.Kty == "RSA" && errN == nil && errE == nil {
			keys[key.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		}
	}
	if len(keys) == 0 {
		return nil, 0, errors.New("the key server sent no usable keys")
	}

	// "Cache-Control: max-age=3600" allows 3600 seconds, and "Age: 20" says that
	// 20 of them have passed. A missing number counts as 0.
	seconds, passed := 0, 0
	if found := maxAge.FindStringSubmatch(res.Header.Get("Cache-Control")); found != nil {
		seconds, _ = strconv.Atoi(found[1])
	}
	passed, _ = strconv.Atoi(res.Header.Get("Age"))
	return keys, time.Duration(seconds-passed) * time.Second, nil
}

// googleLogin finds or creates the account of a checked proof and logs it in.
func (s Service) googleLogin(ctx context.Context, claims googleClaims) (access, refresh string, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// Google's number comes first: the person's email can change.
		accountID, err := q.GetAccountIDByGoogleID(ctx, claims.Subject)
		if errors.Is(err, pgx.ErrNoRows) {
			email, ok := emailFromGoogle(claims)
			if !ok {
				return errUseCode
			}
			if err := q.CreateAccount(ctx, email); err != nil {
				return err
			}
			accountID, err = q.ConnectGoogle(ctx, db.ConnectGoogleParams{Email: email, GoogleID: claims.Subject})
			if errors.Is(err, pgx.ErrNoRows) {
				return errUseCode
			}
		}
		if err != nil {
			return err
		}
		access, refresh, err = s.startSession(ctx, q, accountID)
		return err
	})
	return access, refresh, err
}

// emailFromGoogle returns the person's email, and false if Google doesn't
// control it. Google checked such an address once, but its mailbox may have a new
// owner since then, who must not get into the account.
func emailFromGoogle(claims googleClaims) (string, bool) {
	email, ok := CleanEmail(claims.Email)
	controlled := strings.HasSuffix(email, "@gmail.com") || claims.CompanyDomain != ""
	return email, ok && claims.EmailVerified && controlled
}
