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

	"github.com/mabid-se/ejaab-api/internal/activity"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// The limits that stop abuse (NFR-036), agreed in the spec of M1-06. The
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
	Google *Provider
	Apple  *Provider
	Places *activity.Places // finds the location of a login. It can be left out
	Secret []byte           // signs access tokens and scrambles login codes

	// ForAdmin is true for the admin login: only admins are emailed, and its
	// codes and limits are separate from those of the app.
	ForAdmin bool
}

// RequestCode answers POST /api/v1/auth/email-code.
func (s Service) RequestCode(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	email, ok := CleanEmail(body.Email)
	if !ok {
		httpx.WriteFieldError(w, "email", BadEmail)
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
	email, code, ok := ReadCode(w, r)
	if !ok {
		return
	}

	access, refresh, err := s.login(r.Context(), email, code, s.Places.SourceOf(r))
	// Go idea: errors.Is checks for one known error, also when it is wrapped
	// inside another one.
	if errors.Is(err, errBadCode) {
		WriteBadCode(w)
		return
	}
	if err != nil {
		slog.Error("login failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

// ReadCode reads an email and its code from the request. If they are badly
// written, it sends the error and returns false, and the handler should stop.
func ReadCode(w http.ResponseWriter, r *http.Request) (email, code string, ok bool) {
	var body struct{ Email, Code string }
	if !httpx.ReadJSON(w, r, &body) {
		return "", "", false
	}
	email, ok = CleanEmail(body.Email)
	if !ok {
		httpx.WriteFieldError(w, "email", BadEmail)
		return "", "", false
	}
	if !IsSixDigits(body.Code) {
		httpx.WriteFieldError(w, "code", "Please enter the 6 digits from the email.")
		return "", "", false
	}
	return email, body.Code, true
}

// WriteBadCode refuses an emailed code without saying why.
func WriteBadCode(w http.ResponseWriter) {
	httpx.WriteFieldError(w, "code", "This code is wrong or has expired. Please ask for a new one.")
}

// IsSixDigits says whether a code is well written.
func IsSixDigits(code string) bool {
	return codeFormat.MatchString(code)
}

// BadEmail is the message for an email that CleanEmail refuses.
const BadEmail = "Please enter a valid email address."

// These only catch typing mistakes. The emailed code proves that the address
// is real and belongs to the user.
var (
	emailFormat = regexp.MustCompile(`^[a-z0-9.!#$%&'*+/=?^_{|}~-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	codeFormat  = regexp.MustCompile(`^[0-9]{6}$`)
)

// CleanEmail makes the email lower case, so one person can't get two accounts by
// typing capitals. It returns false if the email is badly written.
func CleanEmail(email string) (string, bool) {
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
		recent, err := q.ListRecentLoginCodes(ctx, db.ListRecentLoginCodesParams{
			Email: email, Ip: ip, ForAdmin: s.ForAdmin,
		})
		if err != nil {
			return err
		}
		limitedIP := ip
		if s.ForAdmin {
			// All admins reach the API through the admin app's server, so they
			// share one address. A stranger could use up a limit for all of them.
			limitedIP = ""
		}
		if wait = secondsToWait(recent, email, limitedIP); wait > 0 {
			return nil
		}
		id, err = q.CreateLoginCode(ctx, db.CreateLoginCodeParams{
			Email: email, CodeHash: s.hashCode(email, code), Ip: ip, ForAdmin: s.ForAdmin,
		})
		return err
	})
	if err != nil || wait > 0 {
		return wait, err
	}

	if s.ForAdmin {
		// The code was saved for everyone, so the limits don't show who is an
		// admin. Only an admin gets the email.
		if isAdmin, err := db.New(s.Pool).IsAdmin(ctx, email); err != nil || !isAdmin {
			return 0, err
		}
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
func (s Service) login(ctx context.Context, email, code string, from activity.Source) (access, refresh string, err error) {
	// Go idea: BeginFunc runs this function in a transaction. If it returns an
	// error, everything it changed in the database is undone.
	codeOK := false
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		if codeOK, err = s.UseCode(ctx, q, email, code); err != nil || !codeOK {
			return err // nil for a wrong code: an error would undo counting it
		}
		if err := q.CreateAccount(ctx, email); err != nil {
			return err
		}
		accountID, err := q.GetAccountID(ctx, email)
		if err != nil {
			return err
		}
		access, refresh, err = s.startSession(ctx, q, accountID, from)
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

// startSession logs an account in, records that, and returns its access token and
// refresh token. q must be in the transaction that found or created the account.
func (s Service) startSession(ctx context.Context, q *db.Queries, accountID pgtype.UUID, from activity.Source) (access, refresh string, err error) {
	// The apps never look inside a refresh token: it is only long random text.
	refresh = rand.Text() + rand.Text()
	err = q.CreateSession(ctx, db.CreateSessionParams{AccountID: accountID, RefreshTokenHash: HashToken(refresh)})
	if err != nil {
		return "", "", err
	}
	if err := activity.RecordLogin(ctx, q, accountID, from); err != nil {
		return "", "", err
	}
	access, err = s.accessToken(accountID.String())
	return access, refresh, err
}

// UseCode checks an emailed code and marks it as used. It returns false for a
// code that must be refused, and counts wrong ones. q must be in a transaction
// that is saved in both cases.
func (s Service) UseCode(ctx context.Context, q *db.Queries, email, code string) (bool, error) {
	saved, err := q.GetNewestLoginCode(ctx, db.GetNewestLoginCodeParams{Email: email, ForAdmin: s.ForAdmin})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if saved.Expired || saved.UsedAt.Valid || saved.WrongTries >= maxWrongTries {
		return false, nil
	}
	// hmac.Equal always takes the same time, so timing gives no hints.
	if !hmac.Equal(saved.CodeHash, s.hashCode(email, code)) {
		return false, q.AddWrongTry(ctx, saved.ID)
	}
	return true, q.MarkLoginCodeUsed(ctx, saved.ID)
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
