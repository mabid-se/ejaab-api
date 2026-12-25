// Package auth signs people up and logs them in.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// The limits that stop abuse (NFR-036), agreed in the spec of S1.2.1. The
// 10 minutes that a code works are in auth.sql.
const (
	maxWrongTries       = 5
	secondsBetweenCodes = 60
	maxCodesPerEmail    = 5  // in an hour
	maxCodesPerIP       = 20 // in an hour, from one internet address
)

var errEmailFailed = errors.New("email service failed")

// errBadCode is the same for every reason, so a guesser learns nothing.
var errBadCode = errors.New("wrong or expired login code")

// Service holds what the login endpoints need.
type Service struct {
	Pool   *pgxpool.Pool
	Email  notify.Resend
	Secret []byte // signs access tokens and scrambles login codes
}

// RequestCode answers POST /api/v1/auth/email-code.
func (s Service) RequestCode(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	email, ok := cleanEmail(body.Email)
	if !ok {
		httpx.WriteFieldError(w, "email", badEmail)
		return
	}

	// RemoteAddr is "address:port". Only the address matters here.
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	wait := 0
	if err == nil {
		wait, err = s.sendCode(r.Context(), email, ip)
	}
	if errors.Is(err, errEmailFailed) {
		slog.Error("login code not sent", "error", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "We could not send the email. Please try again.")
		return
	}
	if err != nil {
		slog.Error("login code not created", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
		return
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many requests. Please wait and try again.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// VerifyCode answers POST /api/v1/auth/email-code/verify.
func (s Service) VerifyCode(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Code string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	email, ok := cleanEmail(body.Email)
	if !ok {
		httpx.WriteFieldError(w, "email", badEmail)
		return
	}
	if !codeFormat.MatchString(body.Code) {
		httpx.WriteFieldError(w, "code", "Please enter the 6 digits from the email.")
		return
	}

	access, refresh, err := s.login(r.Context(), email, body.Code)
	// Go idea: errors.Is checks for one known error, also when it is wrapped
	// inside another one.
	if errors.Is(err, errBadCode) {
		httpx.WriteFieldError(w, "code", "This code is wrong or has expired. Please ask for a new one.")
		return
	}
	if err != nil {
		slog.Error("login failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

const badEmail = "Please enter a valid email address."

// These only catch typing mistakes. The emailed code proves that the address
// is real and belongs to the user.
var (
	emailFormat = regexp.MustCompile(`^[a-z0-9.!#$%&'*+/=?^_{|}~-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	codeFormat  = regexp.MustCompile(`^[0-9]{6}$`)
)

// cleanEmail makes the email lower case, so one person can't get two accounts by
// typing capitals. It returns false if the email is badly written.
func cleanEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	return email, len(email) <= 254 && emailFormat.MatchString(email)
}

// sendCode stores a new code and emails it. If the user has asked too often, it
// sends nothing and returns how many seconds they must wait.
func (s Service) sendCode(ctx context.Context, email, ip string) (int, error) {
	// crypto/rand can't be predicted, unlike the ordinary math/rand.
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return 0, err
	}
	code := fmt.Sprintf("%06d", number) // 42 becomes "000042"

	wait := 0
	var id pgtype.UUID
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.LockLoginCodes(ctx); err != nil {
			return err
		}
		if err := q.DeleteOldLoginCodes(ctx); err != nil {
			return err
		}
		recent, err := q.ListRecentLoginCodes(ctx, db.ListRecentLoginCodesParams{Email: email, Ip: ip})
		if err != nil {
			return err
		}
		if wait = secondsToWait(recent, email, ip); wait > 0 {
			return nil
		}
		id, err = q.CreateLoginCode(ctx, db.CreateLoginCodeParams{
			Email: email, CodeHash: s.hashCode(email, code), Ip: ip,
		})
		return err
	})
	if err != nil || wait > 0 {
		return wait, err
	}

	// The email is sent after the transaction, so a slow email service doesn't
	// keep other users waiting for the lock.
	if err := s.Email.SendLoginCode(ctx, email, code); err != nil {
		// Forget this code, so the user can retry at once. WithoutCancel lets
		// this run even if the user has closed the app.
		if err := db.New(s.Pool).DeleteLoginCode(context.WithoutCancel(ctx), id); err != nil {
			slog.Error("unsent login code not deleted", "error", err)
		}
		return 0, fmt.Errorf("%w: %w", errEmailFailed, err)
	}
	return 0, nil
}

// secondsToWait applies the limits to the codes of the last hour, newest first.
// 0 means that a new code is allowed.
func secondsToWait(recent []db.ListRecentLoginCodesRow, email, ip string) int {
	const hour = 3600
	wait, forEmail, forIP := 0, 0, 0
	for _, code := range recent {
		age := int(code.AgeSeconds)
		if code.Email == email {
			forEmail++
			if forEmail == 1 {
				wait = max(wait, secondsBetweenCodes-age)
			}
			if forEmail == maxCodesPerEmail {
				wait = max(wait, hour-age)
			}
		}
		if code.Ip == ip {
			forIP++
			if forIP == maxCodesPerIP {
				wait = max(wait, hour-age)
			}
		}
	}
	return wait
}

// login checks the code, creates the account if it is new, and returns an
// access token and a refresh token.
func (s Service) login(ctx context.Context, email, code string) (access, refresh string, err error) {
	// The apps never look inside a refresh token: it is only long random text.
	refresh = rand.Text() + rand.Text()

	// Go idea: BeginFunc runs this function in a transaction. If it returns an
	// error, everything it changed in the database is undone.
	codeOK := false
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		saved, err := q.GetNewestLoginCode(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if saved.Expired || saved.UsedAt.Valid || saved.WrongTries >= maxWrongTries {
			return nil
		}
		// hmac.Equal always takes the same time, so timing gives no hints.
		if !hmac.Equal(saved.CodeHash, s.hashCode(email, code)) {
			// No error here: that would undo counting the wrong try.
			return q.AddWrongTry(ctx, saved.ID)
		}
		codeOK = true

		if err := q.MarkLoginCodeUsed(ctx, saved.ID); err != nil {
			return err
		}
		if err := q.CreateAccount(ctx, email); err != nil {
			return err
		}
		accountID, err := q.GetAccountID(ctx, email)
		if err != nil {
			return err
		}
		// The token is long and random, so a plain hash is enough here.
		hash := sha256.Sum256([]byte(refresh))
		err = q.CreateSession(ctx, db.CreateSessionParams{AccountID: accountID, RefreshTokenHash: hash[:]})
		if err != nil {
			return err
		}
		access, err = s.accessToken(accountID.String())
		return err
	})
	if err != nil {
		return "", "", err
	}
	if !codeOK {
		return "", "", errBadCode
	}
	return access, refresh, nil
}

// accessToken creates a JWT: a small text that says who the user is, signed
// with our secret key so that nobody can change it.
func (s Service) accessToken(accountID string) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   accountID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute)),
	}).SignedString(s.Secret)
}

// hashCode scrambles a code. There are only a million codes, so a plain hash
// could be undone by trying them all. HMAC mixes in our secret key, which is
// not in the database.
func (s Service) hashCode(email, code string) []byte {
	mac := hmac.New(sha256.New, s.Secret)
	mac.Write([]byte("login-code:" + email + ":" + code))
	return mac.Sum(nil)
}
