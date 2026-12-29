package verification

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// A verified person who changes their name, gender or date of birth keeps the old one until
// an officer approves the new one. The change starts in profiles and accounts, is sent with
// the submit endpoints, and can be cancelled here.

var errNoChange = errors.New("there is no change to cancel")

// describeChange is the "identityChange" of the answers, or nil without a change. It only
// names a new date of birth.
func describeChange(who person) any {
	if who.change == nil {
		return nil
	}
	status := "not_sent"
	if who.inReview {
		status = "in_review"
	}
	return map[string]any{
		"status": status, "fields": who.change.Fields,
		"firstName": who.change.IdentityChange.FirstName, "lastName": who.change.IdentityChange.LastName,
	}
}

// CancelChange answers DELETE /api/v1/profile/identity-change.
func CancelChange(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.EditProfile, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			who, err := readCandidate(ctx, db.New(tx), candidate)
			if err != nil {
				return profiles.Change{}, err
			}
			if err := cancelChange(ctx, db.New(tx), who); err != nil {
				return profiles.Change{}, err
			}
			fields := who.change.Fields
			if candidate.AccountID != accountID && (slices.Contains(fields, "gender") || slices.Contains(fields, "dateOfBirth")) {
				return profiles.Change{}, profiles.ErrOnlyCandidate // so nothing is saved
			}
			return profiles.Change{Action: "profile_changed", Fields: fields}, nil
		})
		if errors.Is(err, profiles.ErrOnlyCandidate) { // writeChangeError would name the selfie
			httpx.WriteError(w, http.StatusForbidden, "Only the candidate can change this.")
			return
		}
		writeCancelled(w, r, notifier.Pool, accountID, err)
	}
}

// CancelOwnChange answers DELETE /api/v1/representative/identity-change.
func CancelOwnChange(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		err := accounts.AsRepresentative(r.Context(), pool, accountID, func(queries *db.Queries) error {
			own, _, err := readOwn(r.Context(), queries, accountID)
			if err != nil {
				return err
			}
			return cancelChange(r.Context(), queries, own)
		})
		writeCancelled(w, r, pool, accountID, err)
	}
}

// cancelChange deletes a change that was not sent to an officer yet.
func cancelChange(ctx context.Context, queries *db.Queries, who person) error {
	switch {
	case who.change == nil:
		return errNoChange
	case who.inReview:
		return profiles.ErrInReview
	}
	return queries.DeleteIdentityChange(ctx, db.DeleteIdentityChangeParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID,
	})
}

func writeCancelled(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, err error) {
	if err != nil {
		writeChangeError(w, r, pool, accountID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
