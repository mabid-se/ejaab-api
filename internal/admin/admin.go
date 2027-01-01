// Package admin holds the endpoints that only the admin dashboard uses.
package admin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

var (
	errStartAgain = errors.New("admin login token cannot be used")
	errBadAppCode = errors.New("wrong or used authenticator code")
)

// service holds what the admin endpoints need: the emailed-code login, its
// database and its secret key, and what the identity checks and profile reviews use.
type service struct {
	auth.Service
	photos, idImages, chatImages storage.Bucket
	fingerprintKey               []byte // empty: nobody can be approved
	notifier                     notify.Service
	live                         *chat.Live
}

// AddRoutes connects the admin endpoints to their handlers.
func AddRoutes(mux *http.ServeMux, login auth.Service, photos, idImages, chatImages storage.Bucket, fingerprintKey []byte, notifier notify.Service, live *chat.Live) {
	login.ForAdmin = true // login is a copy, so the app login doesn't change
	s := service{login, photos, idImages, chatImages, fingerprintKey, notifier, live}
	mux.HandleFunc("POST /api/v1/admin/auth/email-code", s.RequestCode)
	mux.HandleFunc("POST /api/v1/admin/auth/email-code/verify", s.verifyEmailCode)
	mux.HandleFunc("POST /api/v1/admin/auth/authenticator/verify", s.verifyAppCode)
	mux.HandleFunc("POST /api/v1/admin/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/admin/me", s.forAdmin(me))
	mux.HandleFunc("GET /api/v1/admin/home", s.forAdmin(s.home))
	mux.HandleFunc("GET /api/v1/admin/admins", s.requires(manageAdmins, s.listAdmins))
	mux.HandleFunc("POST /api/v1/admin/admins", s.requires(manageAdmins, s.addAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/admins/{id}", s.requires(manageAdmins, s.changeRole))
	mux.HandleFunc("DELETE /api/v1/admin/admins/{id}", s.requires(manageAdmins, s.removeAdmin))
	mux.HandleFunc("GET /api/v1/admin/audit-log", s.requires(viewAuditLog, s.listAuditLog))
	mux.HandleFunc("GET /api/v1/admin/settings", s.requires(manageSettings, s.listSettings))
	mux.HandleFunc("PUT /api/v1/admin/settings/{key}", s.requires(manageSettings, s.changeSetting))
	mux.HandleFunc("GET /api/v1/admin/option-lists/{list}", s.requires(manageOptionLists, s.getOptionList))
	mux.HandleFunc("POST /api/v1/admin/option-lists/{list}/options", s.requires(manageOptionLists, s.addOption))
	mux.HandleFunc("PATCH /api/v1/admin/options/{id}", s.requires(manageOptionLists, s.changeOption))
	mux.HandleFunc("GET /api/v1/admin/identity-checks", s.requires(reviewIdentity, s.listIdentityChecks))
	mux.HandleFunc("GET /api/v1/admin/identity-checks/{id}", s.requires(viewIDDocuments, s.getIdentityCheck))
	mux.HandleFunc("POST /api/v1/admin/identity-checks/{id}/approve", s.requires(reviewIdentity, s.approveIdentityCheck))
	mux.HandleFunc("POST /api/v1/admin/identity-checks/{id}/reject", s.requires(reviewIdentity, s.rejectIdentityCheck))
	mux.HandleFunc("GET /api/v1/admin/profile-reviews", s.requires(reviewProfiles, s.listProfileReviews))
	mux.HandleFunc("GET /api/v1/admin/profile-reviews/{id}", s.requires(reviewProfiles, s.getProfileReview))
	mux.HandleFunc("POST /api/v1/admin/profile-reviews/{id}/approve", s.requires(reviewProfiles, s.approveProfileReview))
	mux.HandleFunc("POST /api/v1/admin/profile-reviews/{id}/reject", s.requires(reviewProfiles, s.rejectProfileReview))
	mux.HandleFunc("GET /api/v1/admin/chat-images", s.requires(reviewProfiles, s.listChatImages))
	mux.HandleFunc("GET /api/v1/admin/chat-images/{id}", s.requires(reviewProfiles, s.getChatImage))
	mux.HandleFunc("POST /api/v1/admin/chat-images/{id}/approve", s.requires(reviewProfiles, s.decideChatImage(true)))
	mux.HandleFunc("POST /api/v1/admin/chat-images/{id}/reject", s.requires(reviewProfiles, s.decideChatImage(false)))
	mux.HandleFunc("GET /api/v1/admin/users", s.requires(viewUsers, s.searchUsers))
	mux.HandleFunc("GET /api/v1/admin/users/{id}", s.requires(viewUsers, s.getUser))
}

// setup is what an admin needs to add Ejaab to an authenticator app.
//
// Go idea: the text in `json:"..."` is the name of the field in the JSON.
type setup struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// verifyEmailCode answers POST /api/v1/admin/auth/email-code/verify.
func (s service) verifyEmailCode(w http.ResponseWriter, r *http.Request) {
	email, code, ok := auth.ReadCode(w, r)
	if !ok {
		return
	}
	token, newSetup, err := s.stepOne(r.Context(), email, code)
	if err != nil {
		httpx.WriteServerError(w, "admin login step 1 failed", err)
		return
	}
	if token == "" {
		auth.WriteBadCode(w)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"loginToken": token, "setup": newSetup})
}

// stepOne checks the emailed code and returns a login token for step 2, or "" if
// the code is refused. An admin without an authenticator also gets a new setup.
// It is nil for everyone else.
func (s service) stepOne(ctx context.Context, email, code string) (token string, newSetup *setup, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if ok, err := s.UseCode(ctx, q, email, code); err != nil || !ok {
			return err
		}
		admin, err := q.GetAdmin(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // not an admin, or removed after the code was sent
		}
		if err != nil {
			return err
		}

		// The new key is saved with this login only. It becomes the admin's key
		// in step 2, when a right code proves that their app has it.
		var encrypted []byte
		if admin.TotpKey == nil {
			key := make([]byte, 20) // the length that RFC 4226 recommends
			rand.Read(key)          // never fails: Go stops the program instead
			if encrypted, err = s.encrypt(key); err != nil {
				return err
			}
			newSetup = setupFor(email, key)
		}

		if err := q.DeleteOldAdminLogins(ctx); err != nil {
			return err
		}
		token = newToken()
		return q.CreateAdminLogin(ctx, db.CreateAdminLoginParams{
			AdminID: admin.ID, TokenHash: auth.HashToken(token), NewTotpKey: encrypted,
		})
	})
	if err != nil {
		return "", nil, err
	}
	return token, newSetup, nil
}

// verifyAppCode answers POST /api/v1/admin/auth/authenticator/verify.
func (s service) verifyAppCode(w http.ResponseWriter, r *http.Request) {
	var body struct{ LoginToken, Code string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !auth.IsSixDigits(body.Code) {
		httpx.WriteFieldError(w, "code", "Please enter the 6 digits from your authenticator app.")
		return
	}
	token, expiresAt, err := s.stepTwo(r.Context(), body.LoginToken, body.Code)
	switch {
	case errors.Is(err, errStartAgain):
		httpx.WriteError(w, http.StatusUnauthorized, "Your login has expired. Please start again.")
	case errors.Is(err, errBadAppCode):
		httpx.WriteFieldError(w, "code", "This code is wrong or already used. Please enter the newest code from your app.")
	case err != nil:
		httpx.WriteServerError(w, "admin login step 2 failed", err)
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"token": token, "expiresAt": expiresAt.UTC()})
	}
}

// stepTwo checks the code from the authenticator app, saves a first setup, and
// returns an admin token with the time it ends.
func (s service) stepTwo(ctx context.Context, loginToken, code string) (token string, expiresAt time.Time, err error) {
	codeOK := false
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		login, err := q.GetAdminLogin(ctx, auth.HashToken(loginToken))
		if errors.Is(err, pgx.ErrNoRows) {
			return errStartAgain
		}
		if err != nil {
			return err
		}
		if login.TotpKey == nil {
			return errStartAgain
		}
		key, err := s.decrypt(login.TotpKey)
		if err != nil {
			return err
		}
		step, ok := findStep(key, code, time.Now(), login.TotpLastStep)
		if !ok {
			// No error here: that would undo counting the wrong code.
			return q.AddWrongAppCode(ctx, login.ID)
		}
		codeOK = true

		err = q.SaveAppCodeUse(ctx, db.SaveAppCodeUseParams{
			ID: login.AdminID, TotpKey: login.TotpKey, TotpLastStep: step,
		})
		if err != nil {
			return err
		}
		if err := q.DeleteAdminLogin(ctx, login.ID); err != nil {
			return err
		}
		if err := q.AddAuditEntry(ctx, db.AddAuditEntryParams{AdminID: login.AdminID, Action: loggedIn}); err != nil {
			return err
		}
		token = newToken()
		ends, err := q.CreateAdminSession(ctx, db.CreateAdminSessionParams{
			AdminID: login.AdminID, TokenHash: auth.HashToken(token),
		})
		expiresAt = ends.Time
		return err
	})
	if err != nil {
		return "", time.Time{}, err
	}
	if !codeOK {
		return "", time.Time{}, errBadAppCode
	}
	return token, expiresAt, nil
}

// logout answers POST /api/v1/admin/auth/logout. An unknown token is a success
// too: the admin is logged out either way.
func (s service) logout(w http.ResponseWriter, r *http.Request) {
	if err := db.New(s.Pool).DeleteAdminSession(r.Context(), auth.HashToken(auth.BearerToken(r))); err != nil {
		httpx.WriteServerError(w, "admin logout failed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setupFor writes the key in the two forms that authenticator apps accept.
func setupFor(email string, key []byte) *setup {
	const name = "Ejaab%20Admin" // what the app shows, with the space written as %20
	text := base32.StdEncoding.EncodeToString(key)
	return &setup{
		Key: text,
		URL: "otpauth://totp/" + name + ":" + url.PathEscape(email) + "?secret=" + text + "&issuer=" + name,
	}
}

// newToken returns long random text that nobody can guess.
func newToken() string {
	return rand.Text() + rand.Text()
}

// encrypt hides an authenticator key. A hash would not do, because the server
// must read the key again to check codes.
func (s service) encrypt(key []byte) ([]byte, error) {
	box, err := s.cipher()
	if err != nil {
		return nil, err
	}
	return box.Seal(nil, nil, key, nil), nil
}

// decrypt undoes encrypt. It fails if JWT_SECRET has changed since then.
func (s service) decrypt(encrypted []byte) ([]byte, error) {
	box, err := s.cipher()
	if err != nil {
		return nil, err
	}
	return box.Open(nil, nil, encrypted, nil)
}

// cipher uses AES-GCM, the usual way to encrypt small values. Its key is made
// from JWT_SECRET, which is not in the database.
func (s service) cipher() (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, s.Secret)
	mac.Write([]byte("admin-authenticator-key"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	// "WithRandomNonce" makes equal values look different once encrypted.
	return cipher.NewGCMWithRandomNonce(block)
}
