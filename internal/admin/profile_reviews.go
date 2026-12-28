package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const reviewsPageSize = 50

var (
	errProfileChanged    = errors.New("the profile changed after the moderator opened it")
	errProfileIncomplete = errors.New("the profile is not complete")

	// profileRejectReasons are the reasons for which a moderator can reject a profile. The
	// database has the same list.
	profileRejectReasons = []string{
		"photo_not_you", "photo_face_unclear", "photo_not_allowed", "text_contact_details",
		"text_caste_or_complexion", "text_not_allowed", "other",
	}
)

// listProfileReviews answers GET /api/v1/admin/profile-reviews.
func (s service) listProfileReviews(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	waiting, err := q.CountProfileReviews(r.Context())
	if err != nil {
		httpx.WriteServerError(w, "profile reviews not counted", err)
		return
	}
	rows, err := q.ListProfileReviews(r.Context(), db.ListProfileReviewsParams{
		PageSize: reviewsPageSize, Skip: (page - 1) * reviewsPageSize,
	})
	if err != nil {
		httpx.WriteServerError(w, "profile reviews not listed", err)
		return
	}
	list := []map[string]any{}
	for _, row := range rows {
		list = append(list, map[string]any{
			"id": row.ID, "kind": row.Kind, "submittedAt": row.CreatedAt.Time.UTC(),
			"name": strings.TrimSpace(row.FirstName.String + " " + row.LastName.String),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": list, "meta": map[string]int64{"page": page, "pageSize": reviewsPageSize, "total": waiting.Profiles + waiting.Edits},
	})
}

// getProfileReview answers GET /api/v1/admin/profile-reviews/{id}.
func (s service) getProfileReview(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readReviewID(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	review, err := q.GetProfileReview(r.Context(), id)
	if err != nil {
		writeReviewError(w, id, err)
		return
	}
	shown, err := readReviewed(r.Context(), q, review)
	if err != nil {
		writeReviewError(w, id, err)
		return
	}
	version, err := shown.version()
	if err != nil {
		writeReviewError(w, id, err)
		return
	}

	selfie, err := s.idImages.Link(r.Context(), shown.Selfie.String())
	if err != nil {
		writeUnavailable(w, "profile review", id, err)
		return
	}
	photos := []map[string]any{} // not nil, so the dashboard never receives null
	for _, photo := range shown.Photos {
		link, err := s.photos.Link(r.Context(), photo.String())
		if err != nil {
			writeUnavailable(w, "profile review", id, err)
			return
		}
		photos = append(photos, map[string]any{"id": photo, "url": link})
	}

	// This comes before the answer, so nobody sees a selfie without a record of it.
	err = q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
		AdminID: caller.ID, Action: selfieViewed, Target: review.CandidateID.String(),
	})
	if err != nil {
		writeReviewError(w, id, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id": id, "kind": review.Kind, "candidateId": review.CandidateID, "version": version,
		"selfieUrl": selfie, "photos": photos, "profile": shown.Profile, "edit": nil, "flags": shown.flags,
	})
}

// reviewed is what a moderator judges.
type reviewed struct {
	Selfie  pgtype.UUID
	Photos  []pgtype.UUID // the main photo is first
	Profile map[string]any
	flags   []profiles.Flag // they follow from the profile, so they are not in the version
	missing []string        // the same: Profile has them too
}

// readReviewed reads the profile of a review as it is now, or the one photo that waits.
func readReviewed(ctx context.Context, q *db.Queries, review db.GetProfileReviewRow) (reviewed, error) {
	if review.Kind == "main_photo" {
		return reviewed{Selfie: review.SelfieFile, Photos: []pgtype.UUID{review.PhotoID}, flags: []profiles.Flag{}}, nil
	}
	profile, err := q.GetProfile(ctx, review.AccountID)
	if err != nil {
		return reviewed{}, err
	}
	sections, err := profiles.Read(ctx, q, profile)
	if err != nil {
		return reviewed{}, err
	}
	photos, err := q.ListPhotos(ctx, review.CandidateID)
	if err != nil {
		return reviewed{}, err
	}
	shown := reviewed{
		Selfie: review.SelfieFile, Profile: sections,
		flags: profiles.FlagTexts(profile.Candidate), missing: profiles.Missing(profile),
	}
	for _, photo := range photos {
		shown.Photos = append(shown.Photos, photo.ID)
	}
	return shown, nil
}

// version is a short fingerprint of what is shown. The same things always give the same
// text, and any change gives another one. So an approval can prove what the moderator saw,
// and nothing has to be saved.
//
// Go idea: JSON only gets the fields that start with a capital, so the last two are
// left out. It writes a map in alphabetical order, so the text doesn't change by itself.
func (r reviewed) version() (string, error) {
	text, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:]), nil
}

// approveProfileReview answers POST /api/v1/admin/profile-reviews/{id}/approve.
func (s service) approveProfileReview(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readReviewID(w, r)
	if !ok {
		return
	}
	var body struct{ Version string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	var candidate pgtype.UUID // the account to notify
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		review, err := lockOpenReview(r.Context(), q, id)
		if err != nil {
			return err
		}
		if err := checkApproval(r.Context(), q, review, body.Version); err != nil {
			return err
		}
		candidate = review.AccountID
		return decideReview(r.Context(), q, review, profileApproved, db.DecideProfileReviewParams{
			ID: id, Status: "approved", DecidedBy: caller.ID, RejectReasons: []string{},
		})
	})
	if err != nil {
		writeReviewError(w, id, err)
		return
	}
	s.notifier.Send(candidate, notify.ReviewUpdated)
	w.WriteHeader(http.StatusNoContent)
}

// checkApproval returns an error if the profile is not the one that the moderator saw, or
// if an answer was emptied while it waited. A live profile is always complete.
func checkApproval(ctx context.Context, q *db.Queries, review db.GetProfileReviewRow, seen string) error {
	now, err := readReviewed(ctx, q, review)
	if err != nil {
		return err
	}
	version, err := now.version()
	if err != nil {
		return err
	}
	if version != seen {
		return errProfileChanged
	}
	if len(now.missing) > 0 {
		return errProfileIncomplete
	}
	return nil
}

// rejectProfileReview answers POST /api/v1/admin/profile-reviews/{id}/reject.
func (s service) rejectProfileReview(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readReviewID(w, r)
	if !ok {
		return
	}
	var body struct {
		Reasons []string
		Note    string // null becomes "" here
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	reasons := []string{} // each reason once
	for _, reason := range body.Reasons {
		if !slices.Contains(profileRejectReasons, reason) {
			reasons = nil
			break
		}
		if !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	if len(reasons) == 0 {
		httpx.WriteFieldError(w, "reasons", "Please choose at least one reason.")
		return
	}
	note := profiles.CleanText(body.Note)
	if note == "" && slices.Contains(reasons, "other") {
		httpx.WriteFieldError(w, "note", "Please write what is wrong.")
		return
	}
	if utf8.RuneCountInString(note) > 500 { // the database has the same limit
		httpx.WriteFieldError(w, "note", "Please use up to 500 characters.")
		return
	}
	var candidate pgtype.UUID // the account to notify
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		review, err := lockOpenReview(r.Context(), q, id)
		if err != nil {
			return err
		}
		candidate = review.AccountID
		return decideReview(r.Context(), q, review, profileRejected, db.DecideProfileReviewParams{
			ID: id, Status: "rejected", DecidedBy: caller.ID, RejectReasons: reasons,
			Note: pgtype.Text{String: note, Valid: note != ""},
		})
	})
	if err != nil {
		writeReviewError(w, id, err)
		return
	}
	s.notifier.Send(candidate, notify.ReviewUpdated)
	w.WriteHeader(http.StatusNoContent)
}

// lockOpenReview reads a review that is in the queue and that nobody has decided yet, and
// makes others wait.
func lockOpenReview(ctx context.Context, q *db.Queries, id pgtype.UUID) (db.GetProfileReviewRow, error) {
	if _, err := q.LockReviewedCandidate(ctx, id); err != nil {
		return db.GetProfileReviewRow{}, err
	}
	status, err := q.GetReviewStatus(ctx, id)
	if err == nil && status != "pending" {
		err = errAlreadyDecided
	}
	if err != nil {
		return db.GetProfileReviewRow{}, err
	}
	return q.GetProfileReview(ctx, id)
}

// decideReview saves a decision, what follows from it, and the entry in the audit log.
func decideReview(ctx context.Context, q *db.Queries, review db.GetProfileReviewRow, action string, decision db.DecideProfileReviewParams) error {
	if err := q.DecideProfileReview(ctx, decision); err != nil {
		return err
	}
	var err error
	switch {
	case review.Kind == "profile": // the profile's status uses the same words
		err = q.SetApprovalStatus(ctx, db.SetApprovalStatusParams{ID: review.CandidateID, ApprovalStatus: decision.Status})
	case decision.Status == "approved":
		err = q.MakeMainPhoto(ctx, review.PhotoID)
	case slices.Contains(decision.RejectReasons, "photo_not_allowed"):
		_, err = q.RemovePhoto(ctx, db.RemovePhotoParams{ID: review.PhotoID, CandidateID: review.CandidateID})
	}
	if err != nil {
		return err
	}
	return q.AddAuditEntry(ctx, db.AddAuditEntryParams{
		AdminID: decision.DecidedBy, Action: action, Target: review.CandidateID.String(),
	})
}

// readReviewID reads the review's ID from the address. If it is wrong, it sends a 404
// error and returns false.
func readReviewID(w http.ResponseWriter, r *http.Request) (id pgtype.UUID, ok bool) {
	if id.Scan(r.PathValue("id")) != nil {
		writeReviewError(w, id, pgx.ErrNoRows)
		return id, false
	}
	return id, true
}

// writeReviewError answers when a review can't be shown or decided.
func writeReviewError(w http.ResponseWriter, id pgtype.UUID, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "Review not found.")
	case errors.Is(err, errAlreadyDecided):
		httpx.WriteError(w, http.StatusConflict, "This was already decided.")
	case errors.Is(err, errProfileChanged):
		httpx.WriteError(w, http.StatusConflict, "This profile has changed. Please look at it again.")
	case errors.Is(err, errProfileIncomplete):
		httpx.WriteError(w, http.StatusConflict, "This profile is not complete. Please reject it.")
	default:
		httpx.WriteServerError(w, "profile review failed", fmt.Errorf("review %s: %w", id, err))
	}
}
