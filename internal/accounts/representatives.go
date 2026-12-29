package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// relationships says what a representative can be to the candidate. The database has
// the same list.
var relationships = []string{"father", "mother", "brother", "sister", "uncle", "aunt", "grandparent", "guardian",
	"other_relative", "friend"}

const relationshipProblem = "Please choose one of the options."

// conflict is the message for a change that is not possible now, sent as a 409.
//
// Go idea: any type with an Error method is an error, so the functions below can
// return this message in the same way as a database problem.
type conflict string

func (e conflict) Error() string { return string(e) }

const (
	ErrNotRepresentative = conflict("Only a representative can do this.")
	ErrNoOwnName         = conflict("Please add your own name first.")
	errAlreadyManages    = conflict("You already manage a profile.")
	errNoDraft           = conflict("There is no profile yet.")
	errCandidateJoined   = conflict("Only the candidate can do this now.")
)

// changeAsRepresentative runs a change by a representative and answers with this
// status, or says what is wrong.
func changeAsRepresentative(
	w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, status int,
	change func(queries *db.Queries) error,
) {
	if err := AsRepresentative(r.Context(), pool, accountID, change); err != nil {
		writeChangeError(w, err)
		return
	}
	w.WriteHeader(status)
}

// AsRepresentative runs a change by a representative. The account is locked, so two
// changes by the same person wait for each other. If change returns an error, nothing
// is saved.
func AsRepresentative(
	ctx context.Context, pool *pgxpool.Pool, accountID pgtype.UUID, change func(queries *db.Queries) error,
) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		accountType, err := queries.LockAccount(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAccountDeleted
		}
		if err != nil {
			return err
		}
		if accountType.String != "representative" {
			return ErrNotRepresentative
		}
		return change(queries)
	})
}

// writeChangeError answers when a change was refused or failed.
func writeChangeError(w http.ResponseWriter, err error) {
	// Go idea: errors.As looks for an error of this type, and copies it into notNow.
	var notNow conflict
	var question profiles.NotConfirmed
	switch {
	case errors.As(err, &notNow):
		httpx.WriteError(w, http.StatusConflict, string(notNow))
	case errors.As(err, &question):
		question.Write(w)
	case errors.Is(err, profiles.ErrInReview):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrAccountDeleted):
		auth.WriteLogInAgain(w)
	case errors.Is(err, errLinkClosed):
		httpx.WriteError(w, http.StatusGone, "This link no longer works. Please ask for a new one.")
	case errors.Is(err, errNotAgreed):
		httpx.WriteFieldError(w, "agreed", "Please agree first.")
	case errors.Is(err, errWrongRelationship):
		httpx.WriteFieldError(w, "relationship", relationshipProblem)
	case errors.Is(err, errTooManyLinks):
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many links today. Please try again tomorrow.")
	default:
		httpx.WriteServerError(w, "draft or link not changed", err)
	}
}

// ErrAccountDeleted says that the user must log in again.
var ErrAccountDeleted = errors.New("the account is deleted")

// checkFullName cleans a first name and a surname. If one is wrong, it writes the
// answer and returns false. The surname can be empty.
func checkFullName(w http.ResponseWriter, first, last string) (firstName string, lastName pgtype.Text, ok bool) {
	first, last = strings.TrimSpace(first), strings.TrimSpace(last)
	if !profiles.IsName(first) {
		httpx.WriteFieldError(w, "firstName", profiles.NameProblem)
		return "", lastName, false
	}
	if last != "" && !profiles.IsName(last) {
		httpx.WriteFieldError(w, "lastName", profiles.NameProblem)
		return "", lastName, false
	}
	return first, pgtype.Text{String: last, Valid: last != ""}, true
}

// SetRepresentativeName answers PUT /api/v1/representative.
func SetRepresentativeName(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			FirstName, LastName string
			Confirmed           bool // the user saw the warning
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		firstName, lastName, ok := checkFullName(w, body.FirstName, body.LastName)
		if !ok {
			return
		}
		changeAsRepresentative(w, r, pool, accountID, http.StatusNoContent, func(queries *db.Queries) error {
			inReview, err := queries.HasPendingCheck(r.Context(), db.HasPendingCheckParams{RepresentativeID: accountID})
			if err != nil {
				return err
			}
			if inReview { // an officer compares this name with the ID now
				return profiles.ErrInReview
			}
			own, err := queries.GetRepresentative(r.Context(), accountID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) { // no row: this is their first name
				return err
			}
			if profiles.WasVerified(own.VerificationStatus) {
				return changeVerifiedName(r.Context(), queries, own, body.Confirmed, db.SaveRepresentativeNameChangeParams{
					RepresentativeID: accountID, FirstName: firstName, LastName: lastName,
				})
			}
			return queries.SaveRepresentativeName(r.Context(), db.SaveRepresentativeNameParams{
				AccountID: accountID, FirstName: firstName, LastName: lastName,
			})
		})
	}
}

// changeVerifiedName lets a new name wait for an officer, after the user has confirmed it.
// The old name stays until then.
func changeVerifiedName(
	ctx context.Context, queries *db.Queries, own db.GetRepresentativeRow, confirmed bool, name db.SaveRepresentativeNameChangeParams,
) error {
	if name.FirstName == own.FirstName && name.LastName == own.LastName {
		return nil
	}
	if !confirmed {
		row, err := queries.GetIdentityChange(ctx, db.GetIdentityChangeParams{RepresentativeID: name.RepresentativeID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Without a row, waiting is empty, so it is never the same name.
		if waiting := row.IdentityChange; name.FirstName != waiting.FirstName || name.LastName != waiting.LastName {
			return profiles.ErrIdentityNotConfirmed
		}
	}
	return queries.SaveRepresentativeNameChange(ctx, name)
}

// CreateDraft answers POST /api/v1/representative/candidate.
func CreateDraft(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ FirstName, LastName, Gender, DateOfBirth, Country, Relationship string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		firstName, lastName, ok := checkFullName(w, body.FirstName, body.LastName)
		if !ok {
			return
		}
		if body.Gender != "male" && body.Gender != "female" {
			httpx.WriteFieldError(w, "gender", genderProblem)
			return
		}
		dateOfBirth, problem := checkDateOfBirth(body.DateOfBirth, time.Now().UTC())
		if problem != "" {
			httpx.WriteFieldError(w, "dateOfBirth", problem)
			return
		}
		if !slices.Contains(relationships, body.Relationship) {
			httpx.WriteFieldError(w, "relationship", relationshipProblem)
			return
		}
		if !checkCountry(w, r, pool, body.Country) {
			return
		}
		changeAsRepresentative(w, r, pool, accountID, http.StatusCreated, func(queries *db.Queries) error {
			own, err := queries.GetRepresentative(r.Context(), accountID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoOwnName
			}
			if err != nil {
				return err
			}
			if own.Role.Valid {
				return errAlreadyManages
			}
			candidateID, err := queries.CreateDraft(r.Context(), db.CreateDraftParams{
				FirstName: pgtype.Text{String: firstName, Valid: true}, LastName: lastName, Gender: body.Gender,
				DateOfBirth: pgtype.Date{Time: dateOfBirth, Valid: true}, Country: pgtype.Text{String: body.Country, Valid: true},
			})
			if err != nil {
				return err
			}
			return queries.LinkRepresentative(r.Context(), db.LinkRepresentativeParams{
				CandidateID: candidateID, AccountID: accountID,
				Relationship: pgtype.Text{String: body.Relationship, Valid: true},
				Role:         "full_manager", Permissions: rolePermissions["full_manager"],
			})
		})
	}
}

// CorrectDraft answers PATCH /api/v1/representative/candidate.
func CorrectDraft(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// A pointer stays nil when an answer is left out, and then it doesn't change.
		var body struct{ Gender, DateOfBirth, Relationship *string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Gender != nil && *body.Gender != "male" && *body.Gender != "female" {
			httpx.WriteFieldError(w, "gender", genderProblem)
			return
		}
		var dateOfBirth time.Time
		if body.DateOfBirth != nil {
			var problem string
			dateOfBirth, problem = checkDateOfBirth(*body.DateOfBirth, time.Now().UTC())
			if problem != "" {
				httpx.WriteFieldError(w, "dateOfBirth", problem)
				return
			}
		}
		if body.Relationship != nil && !slices.Contains(relationships, *body.Relationship) {
			httpx.WriteFieldError(w, "relationship", relationshipProblem)
			return
		}
		changeAsRepresentative(w, r, pool, accountID, http.StatusNoContent, func(queries *db.Queries) error {
			draft, err := lockDraft(r, queries, accountID)
			if err != nil {
				return err
			}
			// Start with the saved answers and replace only the ones that were sent.
			details := db.CorrectDraftParams{ID: draft.ID, Gender: draft.Gender, DateOfBirth: draft.DateOfBirth}
			if body.Gender != nil {
				details.Gender = *body.Gender
			}
			if body.DateOfBirth != nil {
				details.DateOfBirth.Time = dateOfBirth
			}
			err = profiles.RecordCorrection(r.Context(), queries, accountID, false, func(db.Candidate) error {
				if err := queries.CorrectDraft(r.Context(), details); err != nil {
					return err
				}
				return queries.RemoveWrongGenderPreferences(r.Context(), draft.ID)
			})
			if err != nil {
				return err
			}
			if body.Relationship == nil {
				return nil
			}
			return queries.CorrectRelationship(r.Context(), db.CorrectRelationshipParams{
				AccountID: accountID, Relationship: pgtype.Text{String: *body.Relationship, Valid: true},
			})
		})
	}
}

// CancelDraft answers DELETE /api/v1/representative/candidate.
func CancelDraft(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		changeAsRepresentative(w, r, pool, accountID, http.StatusNoContent, func(queries *db.Queries) error {
			draft, err := lockDraft(r, queries, accountID)
			if err != nil {
				return err
			}
			return hideDraft(r.Context(), queries, draft.ID)
		})
	}
}

// hideDraft hides a draft that was cancelled or refused, and ends the access to it.
func hideDraft(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID) error {
	if err := queries.HideDraft(ctx, candidateID); err != nil {
		return err
	}
	return queries.EndLinks(ctx, candidateID)
}

// lockDraft finds the draft of a representative. After the candidate has joined, it is
// no longer a draft, and the representative can't correct or cancel it.
func lockDraft(r *http.Request, queries *db.Queries, accountID pgtype.UUID) (db.LockManagedCandidateRow, error) {
	candidate, err := queries.LockManagedCandidate(r.Context(), accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return candidate, errNoDraft
	}
	if err == nil && candidate.AccountID.Valid {
		return candidate, errCandidateJoined
	}
	return candidate, err
}

// readRepresentative is the "representative" part of an account: their name and the
// profile they manage or wait for. It is nil until they have saved their name.
func readRepresentative(r *http.Request, queries *db.Queries, accountID pgtype.UUID) (any, error) {
	own, err := queries.GetRepresentative(r.Context(), accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var candidate any // stays null in the JSON when they manage no profile
	if own.Role.Valid {
		candidate = map[string]any{
			"firstName": own.CandidateFirstName, "relationship": own.Relationship, "role": own.Role,
			"permissions": own.Permissions, "status": own.Status,
			"consentStatus": profiles.ConsentStatus(own.Joined, own.Agreed, own.HasSelfie),
		}
	}
	return map[string]any{"firstName": own.FirstName, "lastName": own.LastName, "candidate": candidate}, nil
}
