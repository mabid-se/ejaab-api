package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// NewApple prepares Apple sign-in with our app's IDs at Apple.
func NewApple(clientIDs []string) *Provider {
	return &Provider{
		Name:      "Apple",
		Issuers:   []string{"https://appleid.apple.com"},
		KeysURL:   "https://appleid.apple.com/auth/keys",
		ClientIDs: clientIDs,
	}
}

// LogInWithApple answers POST /api/v1/auth/apple.
func (s Service) LogInWithApple(w http.ResponseWriter, r *http.Request) {
	s.logInWithProof(w, r, s.Apple, appleAccount)
}

// appleAccount finds or creates the account of a proof from Apple.
func appleAccount(ctx context.Context, q *db.Queries, claims proofClaims) (pgtype.UUID, error) {
	// Apple's ID comes first: the email can change, or be missing.
	accountID, err := q.GetAccountIDByAppleID(ctx, claims.Subject)
	if !errors.Is(err, pgx.ErrNoRows) {
		return accountID, err
	}
	email, ok := CleanEmail(claims.Email)
	if !ok || !bool(claims.EmailVerified) {
		return accountID, errUseCode
	}
	if err := q.CreateAccount(ctx, email); err != nil {
		return accountID, err
	}
	accountID, err = q.ConnectApple(ctx, db.ConnectAppleParams{Email: email, AppleID: claims.Subject})
	if errors.Is(err, pgx.ErrNoRows) {
		return accountID, errUseCode
	}
	return accountID, err
}
