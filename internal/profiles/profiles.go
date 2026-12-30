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
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		sections, err := Read(r.Context(), queries, profile)
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, sections)
	}
}

// Read returns a profile as its owner sees it, with every section. Moderators see the
// same (M3-04). It has the age, never the date of birth, and no phone number.
func Read(ctx context.Context, queries *db.Queries, profile db.GetProfileRow) (map[string]any, error) {
	candidate := profile.Candidate
	candidate.Country = residence(candidate, profile.SignUpCountry)
	sections, err := readSections(ctx, queries, candidate, profile.CityName)
	if err != nil {
		return nil, err
	}
	sections["consentStatus"] = ConsentStatus(candidate.AccountID.Valid, profile.Agreed, profile.HasSelfie)
	sections["missing"] = Missing(profile)
	return sections, nil
}

// readSections returns all the answers in a profile, one section for each screen of the app.
func readSections(ctx context.Context, queries *db.Queries, candidate db.Candidate, cityName pgtype.Text) (map[string]any, error) {
	educationAndWork, err := readEducationAndWork(ctx, queries, candidate)
	if err != nil {
		return nil, err
	}
	languagesAndHeight, err := readLanguagesAndHeight(ctx, queries, candidate)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"basics":                   readBasics(candidate, cityName),
		"educationAndWork":         educationAndWork,
		"languagesAndHeight":       languagesAndHeight,
		"texts":                    readTexts(candidate),
		"religion":                 readReligion(candidate),
		"maritalStatusAndChildren": readMaritalStatusAndChildren(candidate),
		"familyAndRelocation":      readFamilyAndRelocation(candidate),
		"careerAndLifestyle":       readCareerAndLifestyle(candidate),
	}, nil
}

// ConsentStatus says whether the candidate still has to agree to a profile that a
// representative made. joined means that the candidate has their own login.
func ConsentStatus(joined, agreed, hasSelfie bool) string {
	switch {
	case !joined:
		return "waiting"
	case !agreed: // they made the profile themselves
		return "not_needed"
	case !hasSelfie:
		return "selfie_needed"
	}
	return "complete"
}

// WriteNoProfile answers when an account has no candidate.
func WriteNoProfile(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) {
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

// Missing lists the answers that are still needed before a profile can go live.
func Missing(profile db.GetProfileRow) []string {
	candidate := profile.Candidate
	fields := []string{} // not nil, so the apps never receive null
	if !candidate.FirstName.Valid {
		fields = append(fields, "firstName")
	}
	if len(candidate.Nationalities) == 0 {
		fields = append(fields, "nationalities")
	}
	if !residence(candidate, profile.SignUpCountry).Valid {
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
	if !profile.HasPhoto {
		fields = append(fields, "photo")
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

// ErrInReview says that an officer is checking what someone wants to change.
const ErrInReview = conflict("We are checking your identity. You can change this afterwards.")

// checkStillAnswered refuses to empty an answer that a live profile needs. The other
// needed answers, such as the city, can never be emptied.
func checkStillAnswered(candidate db.Candidate, field string, answer pgtype.Text) error {
	if isLive(candidate) && !answer.Valid {
		return wrongAnswer{field, "This is needed while your profile is live."}
	}
	return nil
}

// isLive says whether a moderator approved the profile, so it must stay complete.
func isLive(candidate db.Candidate) bool { return candidate.ApprovalStatus == "approved" }

// optionProblem is the message for an answer that is not in its list.
const optionProblem = "Please choose one of the options."

// ErrNoProfile says that the account has no candidate, or is deleted. It is not
// pgx.ErrNoRows, because a missing setting gives that error too.
var ErrNoProfile = errors.New("the account has no profile")

// ChangeProfile runs a change to the profile of a candidate, or the one that a
// representative manages. Every change uses it, so who may change a profile is decided
// only here: the candidate always, and a representative only with this permission. If
// save returns an error, nothing is saved.
func ChangeProfile(
	ctx context.Context, pool *pgxpool.Pool, accountID pgtype.UUID, permission string,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		candidate, err := lockCandidate(ctx, db.New(tx), accountID)
		if err != nil {
			return err
		}
		if candidate.AccountID != accountID {
			if err := checkPermission(ctx, tx, candidate.ID, accountID, permission); err != nil {
				return err
			}
		}
		return save(ctx, tx, candidate)
	})
}

// ReadCandidate reads the profile of a candidate, or the one that a representative manages,
// for something that doesn't change it, such as a search. A representative needs this
// permission.
func ReadCandidate(ctx context.Context, conn db.DBTX, accountID pgtype.UUID, permission string) (db.Candidate, error) {
	profile, err := db.New(conn).GetProfile(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return profile.Candidate, ErrNoProfile
	}
	if err == nil && profile.Candidate.AccountID != accountID {
		err = checkPermission(ctx, conn, profile.Candidate.ID, accountID, permission)
	}
	candidate := profile.Candidate
	candidate.Country = residence(candidate, profile.SignUpCountry)
	return candidate, err
}

// lockCandidate reads the profile of a candidate, or the one that a representative
// manages. Other changes to it wait until this transaction ends.
func lockCandidate(ctx context.Context, queries *db.Queries, accountID pgtype.UUID) (db.Candidate, error) {
	locked, err := queries.LockCandidate(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return locked.Candidate, ErrNoProfile
	}
	candidate := locked.Candidate
	candidate.Country = residence(candidate, locked.SignUpCountry)
	return candidate, err
}

// WriteChangeError answers when ChangeProfile, ReadCandidate or CheckFilter returned an error.
func WriteChangeError(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, err error) {
	// Go idea: errors.As looks for an error of this type, and copies it into wrong.
	var wrong wrongAnswer
	var notNow conflict
	var question NotConfirmed
	switch {
	case errors.As(err, &wrong):
		httpx.WriteFieldError(w, wrong.field, wrong.message)
	case errors.As(err, &notNow):
		httpx.WriteError(w, http.StatusConflict, string(notNow))
	case errors.As(err, &question):
		question.Write(w)
	case errors.Is(err, errNoSuchPhoto):
		httpx.WriteError(w, http.StatusNotFound, "Photo not found.")
	case errors.Is(err, errTooManyNewPhotos):
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many photos today. Please try again tomorrow.")
	case errors.Is(err, errTooManyPhoneCodes):
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many tries today. Please try again tomorrow.")
	case errors.Is(err, ErrOnlyCandidate):
		httpx.WriteError(w, http.StatusForbidden, "Only the candidate can change this.")
	case errors.Is(err, errNoPermission):
		httpx.WriteError(w, http.StatusForbidden, "You do not have permission to do this.")
	case errors.Is(err, errWhatsAppOff):
		httpx.WriteError(w, http.StatusServiceUnavailable, "WhatsApp verification is not available right now.")
	case errors.Is(err, ErrNoProfile):
		WriteNoProfile(w, r, pool, accountID)
	default:
		httpx.WriteServerError(w, "profile not read or saved", err)
	}
}

// saveSection makes a change that is not in the history, such as a privacy setting, and
// answers 204, or says what is wrong. A representative needs this permission. The save
// function checks the answers and writes them.
func saveSection(
	w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, permission string,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) {
	if err := ChangeProfile(r.Context(), pool, accountID, permission, save); err != nil {
		WriteChangeError(w, r, pool, accountID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// findOption finds the option that a candidate chose from a list, and the name of
// its parent. It returns wrong if the list doesn't have the option, or if it is
// hidden and not one of the candidate's current answers.
//
// Go idea: "..." lets a caller give any number of values, which arrive as a list.
func findOption(
	ctx context.Context, conn db.DBTX, list, text string, wrong wrongAnswer, current ...pgtype.UUID,
) (id pgtype.UUID, parentName string, err error) {
	if id.Scan(text) != nil { // not written like an ID
		return id, "", wrong
	}
	option, err := db.New(conn).GetListOption(ctx, db.GetListOptionParams{ID: id, List: list})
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

// AgeOn returns someone's age on a day. A birthday on 29 February moves to 1
// March in other years, as in the 18+ check at sign-up.
func AgeOn(today, dateOfBirth time.Time) int {
	age := today.Year() - dateOfBirth.Year()
	if dateOfBirth.AddDate(age, 0, 0).After(today) { // no birthday yet this year
		age--
	}
	return age
}
