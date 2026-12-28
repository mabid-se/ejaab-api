package verification

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// RejectReasons are the reasons for which an officer can reject an identity. True means
// that it is final: the person can't send it again.
var RejectReasons = map[string]bool{
	"document_expired": false, "document_not_accepted": false, "document_unclear": false,
	"selfie_unclear": false, "selfie_mismatch": false, "details_mismatch": false,
	"under_18": true, "fake_document": true, "already_used": true,
}

var errNothingToSubmit = errors.New("both reviews have started already")

// missingThings are the names of what is still needed before a profile can be sent.
type missingThings []string

func (m missingThings) Error() string { return "the profile is not complete" }

// GetReview answers GET /api/v1/profile/review.
func GetReview(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			profiles.WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		files, err := readFiles(r.Context(), queries, profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "identity not read", err)
			return
		}
		inReview, err := queries.HasPendingCheck(r.Context(), profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "identity check not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"identity":  map[string]any{"status": profile.Candidate.VerificationStatus, "inReview": inReview},
			"profile":   map[string]any{"status": profile.Candidate.ApprovalStatus},
			"canSubmit": checkSubmission(profile, files) == nil,
		})
	}
}

// Submit answers POST /api/v1/profile/submit.
func Submit(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// The profile is locked meanwhile, so a second submission waits and then finds
		// that there is nothing left to send.
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.EditProfile, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			queries := db.New(tx)
			profile, err := queries.GetProfile(ctx, accountID)
			if err != nil {
				return profiles.Change{}, err
			}
			files, err := readFiles(ctx, queries, candidate.ID)
			if err != nil {
				return profiles.Change{}, err
			}
			if err := checkSubmission(profile, files); err != nil {
				return profiles.Change{}, err
			}
			if err := queries.AddIdentityCheck(ctx, candidate.ID); err != nil {
				return profiles.Change{}, err
			}
			if err := queries.AddProfileReview(ctx, candidate.ID); err != nil {
				return profiles.Change{}, err
			}
			return profiles.Change{Action: "profile_submitted"}, queries.SetReviewStatuses(ctx, db.SetReviewStatusesParams{
				ID: candidate.ID, VerificationStatus: "pending", ApprovalStatus: "pending",
			})
		})
		// Go idea: errors.As looks for an error of this type, and copies it into missing.
		var missing missingThings
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.As(err, &missing):
			httpx.WriteFieldErrors(w, missing, "This is still needed.")
		case errors.Is(err, errNothingToSubmit):
			httpx.WriteError(w, http.StatusConflict, "There is nothing to submit.")
		default:
			profiles.WriteChangeError(w, r, notifier.Pool, accountID, err)
		}
	}
}

// checkSubmission returns an error if a profile can't be sent for review now. Until M3-03
// and M3-05 let people send again, both reviews always start together.
func checkSubmission(profile db.GetProfileRow, files db.IdentityFile) error {
	candidate := profile.Candidate
	if candidate.VerificationStatus != "not_submitted" || candidate.ApprovalStatus != "draft" {
		return errNothingToSubmit
	}
	missing := missingThings(profiles.Missing(profile))
	if !files.DocumentType.Valid {
		missing = append(missing, "document")
	}
	if !files.FrontFile.Valid {
		missing = append(missing, "front")
	}
	// Only a passport has no back. Without a document we don't know yet.
	if files.DocumentType.Valid && files.DocumentType.String != "passport" && !files.BackFile.Valid {
		missing = append(missing, "back")
	}
	if !files.SelfieFile.Valid {
		missing = append(missing, "selfie")
	}
	if !candidate.AccountID.Valid { // a draft: the candidate has not agreed to it
		missing = append(missing, "consent")
	}
	if len(missing) > 0 {
		return missing
	}
	return nil
}
