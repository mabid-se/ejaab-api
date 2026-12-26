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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

var (
	errBadProof = errors.New("the proof was refused")
	errUseCode  = errors.New("this person must use an emailed code")
)

// keysClient gives up after 10 seconds, so a silent provider can't keep the user
// waiting.
var keysClient = &http.Client{Timeout: 10 * time.Second}

// Provider is a company that people can sign in with. It checks the signed proofs
// ("ID tokens") that the company gives our app.
//
// The company signs with a private key that only it has. Its public keys can check
// a signature but can't make one, so anyone may download them.
type Provider struct {
	Name      string   // for messages to the user, and for the log
	Issuers   []string // the names that the company signs with
	KeysURL   string   // where its public keys are, or a fake server in tests
	ClientIDs []string // our app's IDs at the company. Empty: this sign-in is off

	// Go idea: requests run at the same time. A "mutex" lets one of them at a
	// time read or change the fields below.
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey // by the name the company gives each key
	keysUntil time.Time                 // when they must be fetched again
}

// proofClaims is what a proof says about the person.
//
// Go idea: the text after a field, called a "tag", gives its name in JSON.
type proofClaims struct {
	jwt.RegisteredClaims        // Subject is the company's fixed ID for the person
	Email                string `json:"email"`
	EmailVerified        yesNo  `json:"email_verified"`
	CompanyDomain        string `json:"hd"` // only for Google Workspace accounts
}

// yesNo is true or false. Apple may send it as the text "true".
type yesNo bool

// UnmarshalJSON reads the value from JSON.
//
// Go idea: the JSON reader calls a method with this name, if a type has one,
// instead of reading the value its own way.
func (y *yesNo) UnmarshalJSON(data []byte) error {
	text := string(data)
	*y = text == "true" || text == `"true"`
	return nil
}

// findAccount finds or creates the account of a checked proof. It returns
// errUseCode if the proof is not enough to open one.
type findAccount func(ctx context.Context, q *db.Queries, claims proofClaims) (pgtype.UUID, error)

// logInWithProof reads a proof from the request, checks it and logs the person in.
func (s Service) logInWithProof(w http.ResponseWriter, r *http.Request, p *Provider, find findAccount) {
	var body struct{ IDToken string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}

	claims, err := p.check(r.Context(), body.IDToken)
	if errors.Is(err, errBadProof) {
		// This doesn't say why the proof was refused.
		httpx.WriteFieldError(w, "idToken", p.Name+" sign-in did not work. Please try again.")
		return
	}
	if err != nil {
		slog.Error("sign-in not available", "provider", p.Name, "error", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, p.Name+" sign-in is not available right now. Please try again or use your email.")
		return
	}

	var access, refresh string
	err = pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		accountID, err := find(r.Context(), q, claims)
		if err != nil {
			return err
		}
		access, refresh, err = s.startSession(r.Context(), q, accountID, s.Places.SourceOf(r))
		return err
	})
	if errors.Is(err, errUseCode) {
		httpx.WriteError(w, http.StatusConflict, "Please log in with a code sent to your email instead.")
		return
	}
	if err != nil {
		httpx.WriteServerError(w, p.Name+" login failed", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

// check returns what the proof says, or errBadProof if it can't be trusted. Any
// other error means that no proof can be checked now.
func (p *Provider) check(ctx context.Context, proof string) (proofClaims, error) {
	var claims proofClaims
	if proof == "" {
		return claims, errBadProof
	}
	if len(p.ClientIDs) == 0 {
		return claims, errors.New(strings.ToUpper(p.Name) + "_CLIENT_IDS is not set")
	}
	keys, err := p.publicKeys(ctx)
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
		jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired(), jwt.WithAudience(p.ClientIDs...))
	if err != nil || !slices.Contains(p.Issuers, claims.Issuer) || claims.Subject == "" {
		return claims, errBadProof
	}
	return claims, nil
}

// publicKeys returns the provider's public keys, and fetches them if it must.
func (p *Provider) publicKeys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	p.mu.Lock()
	keys, until := p.keys, p.keysUntil
	p.mu.Unlock()
	if time.Now().Before(until) {
		return keys, nil
	}

	// The lock is open while fetching, so a slow provider doesn't make requests
	// queue up. Two requests may both fetch, which does no harm.
	keys, keep, err := fetchKeys(ctx, p.KeysURL)
	if err != nil {
		return nil, fmt.Errorf("%s's keys were not fetched: %w", p.Name, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys, p.keysUntil = keys, time.Now().Add(keep)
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
