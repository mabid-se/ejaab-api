package profiles

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// NotConfirmed is the question for a change that is checked again before it goes live.
// Nothing is saved until the user confirms it.
type NotConfirmed string

func (q NotConfirmed) Error() string { return "the user has not confirmed the change" }

const (
	// ErrIdentityNotConfirmed is about a name, gender or date of birth.
	ErrIdentityNotConfirmed  = NotConfirmed("Changing this requires identity verification again.")
	errMainPhotoNotConfirmed = NotConfirmed("We check a new main photo first. Until then, your current one stays.")
)

// Write sends the question. The app knows from the field "confirmed" that it must ask.
func (q NotConfirmed) Write(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusConflict, map[string]any{
		"statusCode": http.StatusConflict, "message": "Please confirm this change.",
		"errors": []map[string]string{{"field": "confirmed", "message": string(q)}},
	})
}

// WasVerified says whether an officer has approved this person's details, so a change of
// them must wait. An expired document doesn't make the details unproven.
func WasVerified(status string) bool { return status == "verified" || status == "expired" }

// saveName saves a candidate's name, or lets it wait when the old one was verified. The
// live name changes nothing: the app also sends it with a new city, for example.
func saveName(ctx context.Context, queries *db.Queries, candidate db.Candidate, name db.SaveNameChangeParams) error {
	switch {
	case !WasVerified(candidate.VerificationStatus):
		return queries.SaveName(ctx, db.SaveNameParams{ID: candidate.ID, FirstName: name.FirstName, LastName: name.LastName})
	case name.FirstName == candidate.FirstName.String && name.LastName == candidate.LastName:
		return nil
	}
	return queries.SaveNameChange(ctx, name)
}

// withChange replaces the live details of a candidate by the ones that wait, if there are
// any, so the history sees a change when it is saved and not when it goes live.
func withChange(ctx context.Context, queries *db.Queries, candidate db.Candidate) (db.Candidate, error) {
	row, err := queries.GetIdentityChange(ctx, db.GetIdentityChangeParams{CandidateID: candidate.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return candidate, nil
	}
	change := row.IdentityChange
	candidate.FirstName, candidate.LastName = pgtype.Text{String: change.FirstName, Valid: true}, change.LastName
	candidate.Gender, candidate.DateOfBirth = change.Gender.String, change.DateOfBirth
	return candidate, err
}
