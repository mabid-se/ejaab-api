package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// NewGoogle prepares Google sign-in with our app's IDs at Google.
func NewGoogle(clientIDs []string) *Provider {
	return &Provider{
		Name:      "Google",
		Issuers:   []string{"https://accounts.google.com", "accounts.google.com"},
		KeysURL:   "https://www.googleapis.com/oauth2/v3/certs",
		ClientIDs: clientIDs,
	}
}

// LogInWithGoogle answers POST /api/v1/auth/google.
func (s Service) LogInWithGoogle(w http.ResponseWriter, r *http.Request) {
	s.logInWithProof(w, r, s.Google, googleAccount)
}

// googleAccount finds or creates the account of a proof from Google.
func googleAccount(ctx context.Context, q *db.Queries, claims proofClaims) (pgtype.UUID, error) {
	// Google's number comes first: the person's email can change.
	accountID, err := q.GetAccountIDByGoogleID(ctx, claims.Subject)
	if !errors.Is(err, pgx.ErrNoRows) {
		return accountID, err
	}
	email, ok := emailFromGoogle(claims)
	if !ok {
		return accountID, errUseCode
	}
	if err := q.CreateAccount(ctx, email); err != nil {
		return accountID, err
	}
	accountID, err = q.ConnectGoogle(ctx, db.ConnectGoogleParams{Email: email, GoogleID: claims.Subject})
	if errors.Is(err, pgx.ErrNoRows) {
		return accountID, errUseCode
	}
	return accountID, err
}

// emailFromGoogle returns the person's email, and false if Google doesn't
// control it. Google checked such an address once, but its mailbox may have a new
// owner since then, who must not get into the account.
func emailFromGoogle(claims proofClaims) (string, bool) {
	email, ok := CleanEmail(claims.Email)
	controlled := strings.HasSuffix(email, "@gmail.com") || claims.CompanyDomain != ""
	return email, ok && bool(claims.EmailVerified) && controlled
}
