package profiles

import (
	"context"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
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
		"verified":   false, // proving that the number is theirs comes with M2-25
	}
}

// SetPhone answers PUT /api/v1/profile/phone.
func SetPhone(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Number, Visibility string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if !fullPhoneNumber.MatchString(body.Number) {
				return wrongAnswer{"number", "Please enter a phone number with its country code, such as +923001234567."}
			}
			// The candidate must choose. The API never chooses for them (DEC-175).
			if body.Visibility != "private" && body.Visibility != "open" {
				return wrongAnswer{"visibility", "Please choose Private or Open."}
			}
			return db.New(tx).SavePhone(ctx, db.SavePhoneParams{
				ID:              candidate.ID,
				PhoneNumber:     pgtype.Text{String: body.Number, Valid: true},
				PhoneVisibility: pgtype.Text{String: body.Visibility, Valid: true},
			})
		})
	}
}

// DeletePhone answers DELETE /api/v1/profile/phone. It also works when there is no
// number.
func DeletePhone(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			// The number and the choice that are left out are saved as NULL.
			return db.New(tx).SavePhone(ctx, db.SavePhoneParams{ID: candidate.ID})
		})
	}
}
