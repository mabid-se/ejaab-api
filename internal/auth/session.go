package auth

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// WriteLogInAgain refuses a user who is not logged in. The answer is the same
// for every reason, so a stranger learns nothing.
func WriteLogInAgain(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusUnauthorized, "Please log in again.")
}

// Refresh answers POST /api/v1/auth/refresh.
func (s Service) Refresh(w http.ResponseWriter, r *http.Request) {
	var body struct{ RefreshToken string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	accountID, err := db.New(s.Pool).RefreshSession(r.Context(), HashToken(body.RefreshToken))
	if errors.Is(err, pgx.ErrNoRows) {
		WriteLogInAgain(w)
		return
	}
	if err != nil {
		httpx.WriteServerError(w, "refresh failed", err)
		return
	}
	access, err := s.accessToken(accountID.String())
	if err != nil {
		httpx.WriteServerError(w, "access token not created", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access})
}

// Logout answers POST /api/v1/auth/logout. An unknown token is a success too:
// the user is logged out either way.
func (s Service) Logout(w http.ResponseWriter, r *http.Request) {
	var body struct{ RefreshToken string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if err := db.New(s.Pool).DeleteSession(r.Context(), HashToken(body.RefreshToken)); err != nil {
		httpx.WriteServerError(w, "logout failed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ForUser protects an endpoint for logged-in users. It checks the access token,
// then calls next with the user's account. Without a valid token, next never runs.
//
// Go idea: a function can receive and return other functions. This one takes a
// handler that needs an account and returns an ordinary handler for the mux.
func (s Service) ForUser(next func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID)) http.HandlerFunc {
	return s.ForUserUntil(func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID, _ time.Time) {
		next(w, r, accountID)
	})
}

// ForUserUntil is ForUser for an endpoint that stays open: next also gets the time at which
// the access token expires, and must stop then.
func (s Service) ForUserUntil(next func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID, expiresAt time.Time)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, expiresAt, err := s.readAccessToken(BearerToken(r))
		if err != nil {
			WriteLogInAgain(w)
			return
		}
		next(w, r, accountID, expiresAt)
	}
}

// ForUserOrGuest is for an endpoint that also works without a login. A request
// without a token reaches next with an empty account ID, whose Valid is false. A
// bad token is still refused, so the app knows that it must refresh.
func (s Service) ForUserOrGuest(next func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			next(w, r, pgtype.UUID{})
			return
		}
		s.ForUser(next)(w, r)
	}
}

// readAccessToken checks the signature and the time, and returns the account and when the
// token expires.
func (s Service) readAccessToken(token string) (accountID pgtype.UUID, expiresAt time.Time, err error) {
	var claims jwt.RegisteredClaims
	// The token itself says how it was signed, so a stranger could write "not
	// signed" there. That is why only our own method (HS256) is accepted.
	_, err = jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) {
		return s.Secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return accountID, expiresAt, err
	}
	err = accountID.Scan(claims.Subject) // fails if it is not an ID
	return accountID, claims.ExpiresAt.Time, err
}

// BearerToken returns the token from the header "Authorization: Bearer <token>",
// or "" if there is none.
func BearerToken(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

// HashToken scrambles a token before it is saved or looked up. A token is long
// and random, so a plain hash is enough.
func HashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}
