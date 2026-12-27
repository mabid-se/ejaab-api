// Package profiles holds the profile of a candidate. Each section, such as the
// basics, has its own endpoint to save it, and one endpoint reads everything.
package profiles

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// Get answers GET /api/v1/profile.
func Get(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		profile, err := db.New(pool).GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		candidate := profile.Candidate
		candidate.Country = residence(candidate, profile.SignUpCountry)
		educationAndWork, err := readEducationAndWork(r.Context(), pool, candidate)
		if err != nil {
			httpx.WriteServerError(w, "chosen options not read", err)
			return
		}
		languagesAndHeight, err := readLanguagesAndHeight(r.Context(), pool, candidate)
		if err != nil {
			httpx.WriteServerError(w, "languages not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"basics":                   readBasics(candidate, profile.CityName),
			"educationAndWork":         educationAndWork,
			"languagesAndHeight":       languagesAndHeight,
			"texts":                    readTexts(candidate),
			"religion":                 readReligion(candidate),
			"maritalStatusAndChildren": readMaritalStatusAndChildren(candidate),
			"familyAndRelocation":      readFamilyAndRelocation(candidate),
			"careerAndLifestyle":       readCareerAndLifestyle(candidate),
			"missing":                  missing(candidate),
		})
	}
}

// writeNoProfile answers when an account has no candidate.
func writeNoProfile(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) {
	_, err := db.New(pool).GetAccount(r.Context(), accountID)
	if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
		auth.WriteLogInAgain(w)
		return
	}
	if err != nil {
		httpx.WriteServerError(w, "account not read", err)
		return
	}
	httpx.WriteError(w, http.StatusConflict, "There is no profile yet.")
}

// missing lists the answers that are still needed before a profile can go live.
func missing(candidate db.Candidate) []string {
	fields := []string{} // not nil, so the apps never receive null
	if !candidate.FirstName.Valid {
		fields = append(fields, "firstName")
	}
	if len(candidate.Nationalities) == 0 {
		fields = append(fields, "nationalities")
	}
	if !candidate.Country.Valid {
		fields = append(fields, "country")
	}
	if !candidate.CityID.Valid {
		fields = append(fields, "city")
	}
	if !candidate.MaritalStatus.Valid {
		fields = append(fields, "maritalStatus")
	}
	if !candidate.Sect.Valid {
		fields = append(fields, "sect")
	}
	return fields
}

// wrongAnswer is an answer that can't be saved, with the message for the user.
//
// Go idea: any type with an Error method is an error. So a section can return a
// wrong answer in the same way as a database problem.
type wrongAnswer struct{ field, message string }

func (e wrongAnswer) Error() string { return "wrong answer in " + e.field }

// conflict is the message for a change that is not possible now, sent as a 409.
type conflict string

func (e conflict) Error() string { return string(e) }

// optionProblem is the message for an answer that is not in its list.
const optionProblem = "Please choose one of the options."

// saveSection saves one section of the user's own profile. Every section uses
// it, so who may change a profile is decided only here. The save function checks
// the answers and writes them. If it returns an error, nothing is saved.
func saveSection(
	w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) {
	err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
		locked, err := db.New(tx).LockCandidate(r.Context(), accountID)
		if err != nil {
			return err
		}
		candidate := locked.Candidate
		candidate.Country = residence(candidate, locked.SignUpCountry)
		return save(r.Context(), tx, candidate)
	})
	// Go idea: errors.As looks for an error of this type, and copies it into wrong.
	var wrong wrongAnswer
	var notNow conflict
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &wrong):
		httpx.WriteFieldError(w, wrong.field, wrong.message)
	case errors.As(err, &notNow):
		httpx.WriteError(w, http.StatusConflict, string(notNow))
	case errors.Is(err, pgx.ErrNoRows): // only LockCandidate returns this
		writeNoProfile(w, r, pool, accountID)
	default:
		httpx.WriteServerError(w, "profile not saved", err)
	}
}

// findOption finds the option that a candidate chose from a list, and the name of
// its parent. It returns wrong if the list doesn't have the option, or if it is
// hidden and not one of the candidate's current answers.
//
// Go idea: "..." lets a caller give any number of values, which arrive as a list.
func findOption(
	ctx context.Context, tx pgx.Tx, list, text string, wrong wrongAnswer, current ...pgtype.UUID,
) (id pgtype.UUID, parentName string, err error) {
	if id.Scan(text) != nil { // not written like an ID
		return id, "", wrong
	}
	option, err := db.New(tx).GetListOption(ctx, db.GetListOptionParams{ID: id, List: list})
	if errors.Is(err, pgx.ErrNoRows) {
		return id, "", wrong
	}
	if err != nil {
		return id, "", err
	}
	if option.Hidden && !slices.Contains(current, id) {
		return id, "", wrong
	}
	return id, option.ParentName, nil
}

// ageOn returns someone's age on a day. A birthday on 29 February moves to 1
// March in other years, as in the 18+ check at sign-up.
func ageOn(today, dateOfBirth time.Time) int {
	age := today.Year() - dateOfBirth.Year()
	if dateOfBirth.AddDate(age, 0, 0).After(today) { // no birthday yet this year
		age--
	}
	return age
}
