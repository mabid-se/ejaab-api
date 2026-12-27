package profiles

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/whatsapp"
)

// fullPhoneNumber is a + with the country code and 8 to 15 digits in total. The
// database and openapi.yaml have the same rule.
var fullPhoneNumber = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// readPhone returns the phone number for the candidate's own settings, or nil if
// there is none.
func readPhone(candidate db.Candidate) any {
	if !candidate.PhoneNumber.Valid {
		return nil
	}
	return map[string]any{
		"number":     candidate.PhoneNumber,
		"visibility": candidate.PhoneVisibility,
		"verified":   candidate.PhoneVerifiedAt.Valid,
	}
}

// savePhone saves the number and who sees it. With another number, the codes for the
// old one stop working.
func savePhone(ctx context.Context, tx pgx.Tx, candidate db.Candidate, number, visibility pgtype.Text) error {
	if number != candidate.PhoneNumber {
		if err := db.New(tx).CancelPhoneCodes(ctx, candidate.ID); err != nil {
			return err
		}
	}
	return db.New(tx).SavePhone(ctx, db.SavePhoneParams{ID: candidate.ID, PhoneNumber: number, PhoneVisibility: visibility})
}

// SetPhone answers PUT /api/v1/profile/phone.
func SetPhone(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Number, Visibility string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, onlyCandidate(accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if !fullPhoneNumber.MatchString(body.Number) {
				return wrongAnswer{"number", "Please enter a phone number with its country code, such as +923001234567."}
			}
			// The candidate must choose. The API never chooses for them (DEC-175).
			if body.Visibility != "private" && body.Visibility != "open" {
				return wrongAnswer{"visibility", "Please choose Private or Open."}
			}
			return savePhone(ctx, tx, candidate,
				pgtype.Text{String: body.Number, Valid: true}, pgtype.Text{String: body.Visibility, Valid: true})
		}))
	}
}

// DeletePhone answers DELETE /api/v1/profile/phone. It also works when there is no
// number.
func DeletePhone(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		saveSection(w, r, pool, accountID, onlyCandidate(accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			return savePhone(ctx, tx, candidate, pgtype.Text{}, pgtype.Text{}) // empty is saved as NULL
		}))
	}
}

// maxPhoneCodesPerDay is how often a candidate can start in 24 hours (NFR-036).
const maxPhoneCodesPerDay = 10

var (
	errTooManyPhoneCodes = errors.New("too many phone verifications in 24 hours")
	errWhatsAppOff       = errors.New("WhatsApp verification is not set up")
)

// StartPhoneVerification answers POST /api/v1/profile/phone/verification. The link
// opens WhatsApp with a message to us. When it arrives, whatsapp.ReceiveMessage
// verifies the number.
func StartPhoneVerification(pool *pgxpool.Pool, wa whatsapp.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		link, codeHash := wa.NewCode()
		var expiresAt pgtype.Timestamptz
		err := ChangeProfile(r.Context(), pool, accountID, onlyCandidate(accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if !wa.Available() {
				return errWhatsAppOff
			}
			if !candidate.PhoneNumber.Valid {
				return conflict("Please add your phone number first.")
			}
			queries := db.New(tx)
			// Old codes hold a phone number and are no longer needed, not even for the limit.
			if err := queries.DeleteOldPhoneCodes(ctx, candidate.ID); err != nil {
				return err
			}
			started, err := queries.CountPhoneCodes(ctx, candidate.ID)
			if err != nil {
				return err
			}
			if started >= maxPhoneCodesPerDay {
				return errTooManyPhoneCodes
			}
			if err := queries.CancelPhoneCodes(ctx, candidate.ID); err != nil { // only the newest code works
				return err
			}
			expiresAt, err = queries.StartPhoneCode(ctx, db.StartPhoneCodeParams{
				CandidateID: candidate.ID, PhoneNumber: candidate.PhoneNumber.String, CodeHash: codeHash,
			})
			return err
		}))
		if err != nil {
			writeChangeError(w, r, pool, accountID, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{"url": link, "expiresAt": expiresAt.Time.UTC()})
	}
}
