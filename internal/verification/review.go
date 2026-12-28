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

var errNothingToSubmit = errors.New("no review is needed now")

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
		who, err := readCandidate(r.Context(), queries, profile.Candidate)
		if err != nil {
			httpx.WriteServerError(w, "identity change not read", err)
			return
		}
		files, err := readFiles(r.Context(), queries, who)
		if err != nil {
			httpx.WriteServerError(w, "identity not read", err)
			return
		}
		// Without a check, newest stays empty: its reason is then null in the JSON.
		newest, err := queries.GetNewestCheck(r.Context(), db.GetNewestCheckParams{CandidateID: profile.Candidate.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteServerError(w, "identity check not read", err)
			return
		}
		review, err := queries.GetNewestProfileReview(r.Context(), profile.Candidate.ID)
		if errors.Is(err, pgx.ErrNoRows) { // never sent
			review.RejectReasons = []string{} // not nil, so the apps never receive null
		} else if err != nil {
			httpx.WriteServerError(w, "profile review not read", err)
			return
		}
		discoverable, err := queries.IsDiscoverable(r.Context(), profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "discoverable not read", err)
			return
		}
		edits, err := readRejectedEdits(r.Context(), queries, profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "rejected edits not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"identity": map[string]any{
				"status": profile.Candidate.VerificationStatus, "inReview": who.inReview,
				"reason": newest.RejectReason, "final": RejectReasons[newest.RejectReason.String],
				"documentExpiresOn": who.document.ExpiresOn,
			},
			"profile": map[string]any{
				"status": profile.Candidate.ApprovalStatus, "reasons": review.RejectReasons, "note": review.Note,
			},
			"discoverable":   discoverable,
			"canSubmit":      checkSubmission(profile, who, files) == nil,
			"identityChange": describeChange(who),
			"rejectedEdits":  edits,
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
			who, err := readCandidate(ctx, queries, candidate)
			if err != nil {
				return profiles.Change{}, err
			}
			files, err := readFiles(ctx, queries, who)
			if err != nil {
				return profiles.Change{}, err
			}
			if err := checkSubmission(profile, who, files); err != nil {
				return profiles.Change{}, err
			}
			return profiles.Change{Action: "profile_submitted"}, startReviews(ctx, queries, candidate, who, files)
		})
		writeSubmitted(w, r, notifier.Pool, accountID, err)
	}
}

// writeSubmitted answers after someone submitted, or says what is missing or wrong.
func writeSubmitted(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, err error) {
	// Go idea: errors.As looks for an error of this type, and copies it into missing.
	var missing missingThings
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &missing):
		httpx.WriteFieldErrors(w, missing, "This is still needed.")
	default:
		writeChangeError(w, r, pool, accountID, err)
	}
}

// readRejectedEdits lists the last edits of a live profile that a moderator rejected.
func readRejectedEdits(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID) ([]map[string]any, error) {
	rows, err := queries.ListRejectedEdits(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	edits := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		edits = append(edits, map[string]any{
			"kind": row.Kind, "field": nil, // only a text has a field, from M3-07 on
			"reasons": row.RejectReasons, "note": row.Note, "decidedAt": row.DecidedAt.Time.UTC(),
		})
	}
	return edits, nil
}

// needsIdentityCheck says whether submitting sends the identity to an officer.
func needsIdentityCheck(who person, files db.IdentityFile) bool {
	return who.status == "not_submitted" || who.status == "resubmission_required" || who.change != nil && !who.inReview ||
		waitsForNewDocument(who) && hasNewFront(who, files)
}

// waitsForNewDocument says whether the approved document has expired, or expires so soon
// that a new one can be sent.
func waitsForNewDocument(who person) bool { return who.document.CanRenew && !who.inReview }

// hasNewFront says whether the front is another image than the one of the approved document.
func hasNewFront(who person, files db.IdentityFile) bool {
	return files.FrontFile.Valid && files.FrontFile != who.document.FrontFile
}

// needsProfileReview says whether submitting sends the profile to a moderator.
func needsProfileReview(candidate db.Candidate) bool {
	return candidate.ApprovalStatus == "draft" || candidate.ApprovalStatus == "rejected"
}

// startReviews starts only the reviews that are needed, so a profile that already waits
// for a moderator keeps its place when the identity is sent again.
func startReviews(ctx context.Context, queries *db.Queries, candidate db.Candidate, who person, files db.IdentityFile) error {
	if needsIdentityCheck(who, files) {
		if err := queries.AddIdentityCheck(ctx, candidate.ID); err != nil {
			return err
		}
		if !profiles.WasVerified(who.status) { // otherwise the old details stay live and verified
			if err := queries.SetVerificationPending(ctx, candidate.ID); err != nil {
				return err
			}
		}
	}
	if needsProfileReview(candidate) {
		if err := queries.AddProfileReview(ctx, candidate.ID); err != nil {
			return err
		}
		return queries.SetApprovalPending(ctx, candidate.ID)
	}
	return nil
}

// checkSubmission returns an error if a profile can't be sent for review now.
func checkSubmission(profile db.GetProfileRow, who person, files db.IdentityFile) error {
	candidate := profile.Candidate
	if candidate.VerificationStatus == "rejected" {
		return errRejectedForGood
	}
	identity, review := needsIdentityCheck(who, files), needsProfileReview(candidate)
	if !identity && !review && !waitsForNewDocument(who) {
		return errNothingToSubmit
	}
	missing := missingThings(profiles.Missing(profile))
	// A profile alone can be sent without a new document, which may not be needed for weeks.
	if identity || !review {
		missing = append(missing, missingFiles(who, files)...)
	}
	if !candidate.AccountID.Valid { // a draft: the candidate has not agreed to it
		missing = append(missing, "consent")
	}
	if len(missing) > 0 {
		return missing
	}
	return nil
}

// missingFiles names what is still needed of the ID and the selfie. When the approved
// document expires, its front is not enough.
func missingFiles(who person, files db.IdentityFile) missingThings {
	var missing missingThings
	if !files.DocumentType.Valid {
		missing = append(missing, "document")
	}
	if !files.FrontFile.Valid || who.document.CanRenew && !hasNewFront(who, files) {
		missing = append(missing, "front")
	}
	// Only a passport has no back. Without a document we don't know yet.
	if files.DocumentType.Valid && files.DocumentType.String != "passport" && !files.BackFile.Valid {
		missing = append(missing, "back")
	}
	if !files.SelfieFile.Valid {
		missing = append(missing, "selfie")
	}
	return missing
}
