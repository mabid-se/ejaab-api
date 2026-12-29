// Package accounts holds what a logged-in user can read and change about their
// own account.
package accounts

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// Get answers GET /api/v1/account.
func Get(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		account, err := db.New(pool).GetAccount(r.Context(), accountID)
		// An access token still works for up to 15 minutes after its account is
		// deleted, so a missing account is an ordinary case, not a server error.
		if errors.Is(err, pgx.ErrNoRows) {
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "account not read", err)
			return
		}
		// The candidate stays null in the JSON until the details are saved.
		var candidate any
		if account.Gender.Valid {
			candidate = map[string]any{"gender": account.Gender, "dateOfBirth": account.DateOfBirth}
		}
		representative, err := readRepresentative(r, db.New(pool), accountID)
		if err != nil {
			httpx.WriteServerError(w, "representative not read", err)
			return
		}
		needed, _, err := VerificationNeeded(r.Context(), db.New(pool), accountID)
		if err != nil {
			httpx.WriteServerError(w, "verification not read", err)
			return
		}
		// Type and Country are pgtype.Text, a text that can be empty in the
		// database. They become null in the JSON when they are. AnalyticsConsent is
		// pgtype.Bool, which does the same for true and false.
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"type": account.Type, "country": account.Country, "candidate": candidate,
			"representative": representative, "analyticsConsent": account.AnalyticsConsent,
			"verificationNeeded": needed,
		})
	}
}

// SetType answers PUT /api/v1/account/type.
func SetType(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Type string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Type != "candidate" && body.Type != "representative" {
			httpx.WriteFieldError(w, "type", "Please choose candidate or representative.")
			return
		}
		var refused bool
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			current, err := queries.LockAccount(r.Context(), accountID)
			if err != nil {
				return err
			}
			hasDetails, err := queries.HasDetails(r.Context(), accountID)
			if err != nil {
				return err
			}
			// Choosing the same type again is fine.
			if refused = hasDetails && body.Type != current.String; refused {
				return nil
			}
			return queries.SetAccountType(r.Context(), db.SetAccountTypeParams{
				ID: accountID, Type: pgtype.Text{String: body.Type, Valid: true},
			})
		})
		if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "account type not saved", err)
			return
		}
		if refused {
			httpx.WriteError(w, http.StatusConflict, "You can't change this after adding your details.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// countryCode matches one two-letter code in capitals, such as PK.
var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// checkCountry says whether Ejaab is open in a country. If it isn't, it writes the
// answer and returns false.
func checkCountry(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, country string) bool {
	if !countryCode.MatchString(country) {
		httpx.WriteFieldError(w, "country", "Please choose your country.")
		return false
	}
	open, err := settings.OpenMarkets(r.Context(), pool)
	if err != nil {
		httpx.WriteServerError(w, "open countries not read", err)
		return false
	}
	if !slices.Contains(open, country) {
		httpx.WriteFieldError(w, "country", "Ejaab is not available in your country yet.")
		return false
	}
	return true
}

// SetCountry answers PUT /api/v1/account/country.
func SetCountry(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Country string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if !checkCountry(w, r, pool, body.Country) {
			return
		}
		changed, err := db.New(pool).SetAccountCountry(r.Context(), db.SetAccountCountryParams{
			ID: accountID, Country: pgtype.Text{String: body.Country, Valid: true},
		})
		if err != nil {
			httpx.WriteServerError(w, "country not saved", err)
			return
		}
		if changed == 0 { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// SetAnalyticsConsent answers PUT /api/v1/account/analytics-consent.
func SetAnalyticsConsent(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// Go idea: *bool is a pointer, which can also be nil (nothing). A plain bool
		// is false when it is missing, so a missing answer would look like "no".
		var body struct{ Allowed *bool }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Allowed == nil {
			httpx.WriteFieldError(w, "allowed", "Please choose yes or no.")
			return
		}
		changed, err := db.New(pool).SetAnalyticsConsent(r.Context(), db.SetAnalyticsConsentParams{
			ID: accountID, AnalyticsConsent: pgtype.Bool{Bool: *body.Allowed, Valid: true},
		})
		if err != nil {
			httpx.WriteServerError(w, "analytics answer not saved", err)
			return
		}
		if changed == 0 { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

const genderProblem = "Please choose male or female."

// SetCandidate answers PUT /api/v1/account/candidate.
func SetCandidate(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			Gender, DateOfBirth string
			Confirmed           bool // the user saw the warning
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Gender != "male" && body.Gender != "female" {
			httpx.WriteFieldError(w, "gender", genderProblem)
			return
		}
		// "Today" is the date in UTC. Pakistan is 5 hours ahead, so nobody there is
		// accepted before their birthday.
		dateOfBirth, problem := checkDateOfBirth(body.DateOfBirth, time.Now().UTC())
		if problem != "" {
			httpx.WriteFieldError(w, "dateOfBirth", problem)
			return
		}
		var accountType pgtype.Text
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			var err error
			accountType, err = queries.LockAccount(r.Context(), accountID)
			if err != nil || accountType.String != "candidate" {
				return err
			}
			birthday := pgtype.Date{Time: dateOfBirth, Valid: true}
			return profiles.RecordCorrection(r.Context(), queries, accountID, body.Confirmed, func(candidate db.Candidate) error {
				if profiles.WasVerified(candidate.VerificationStatus) {
					if candidate.Gender == body.Gender && candidate.DateOfBirth == birthday {
						return nil
					}
					// An officer checks the new details first. Until then the old ones stay.
					return queries.SaveGenderAndBirthChange(r.Context(), db.SaveGenderAndBirthChangeParams{
						CandidateID: candidate.ID, Gender: pgtype.Text{String: body.Gender, Valid: true}, DateOfBirth: birthday,
					})
				}
				candidateID, err := queries.SaveCandidate(r.Context(), db.SaveCandidateParams{
					AccountID: accountID, Gender: body.Gender, DateOfBirth: birthday,
				})
				if err != nil {
					return err
				}
				return queries.RemoveWrongGenderPreferences(r.Context(), candidateID)
			})
		})
		if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
			auth.WriteLogInAgain(w)
			return
		}
		var question profiles.NotConfirmed
		if errors.As(err, &question) {
			question.Write(w)
			return
		}
		if errors.Is(err, profiles.ErrInReview) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "candidate details not saved", err)
			return
		}
		if accountType.String != "candidate" {
			httpx.WriteError(w, http.StatusConflict, "Only a candidate can add these details.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// checkDateOfBirth reads a date like 2000-05-31. If it can't be accepted, it
// also returns the message for the user.
func checkDateOfBirth(text string, today time.Time) (time.Time, string) {
	// Go idea: a date format is written as an example, always this same day:
	// 2 January 2006.
	dateOfBirth, err := time.Parse("2006-01-02", text)
	today = today.Truncate(24 * time.Hour) // drop the time of day
	if err != nil || dateOfBirth.After(today) || dateOfBirth.Before(today.AddDate(-100, 0, 0)) {
		return dateOfBirth, "Please enter a valid date of birth."
	}
	// In a year without 29 February, AddDate moves that birthday to 1 March.
	if dateOfBirth.AddDate(18, 0, 0).After(today) {
		return dateOfBirth, "You must be at least 18 to use Ejaab."
	}
	return dateOfBirth, ""
}
