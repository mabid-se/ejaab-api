package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const reviewsPageSize = 50

// listProfileReviews answers GET /api/v1/admin/profile-reviews.
func (s service) listProfileReviews(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	total, err := q.CountProfileReviews(r.Context())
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
		"data": list, "meta": map[string]int64{"page": page, "pageSize": reviewsPageSize, "total": total},
	})
}

// getProfileReview answers GET /api/v1/admin/profile-reviews/{id}.
func (s service) getProfileReview(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var id pgtype.UUID
	if id.Scan(r.PathValue("id")) != nil { // not written like an ID
		writeReviewError(w, id, pgx.ErrNoRows)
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
}

// readReviewed reads the profile of a review as it is now.
func readReviewed(ctx context.Context, q *db.Queries, review db.GetProfileReviewRow) (reviewed, error) {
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
	shown := reviewed{Selfie: review.SelfieFile, Profile: sections, flags: profiles.FlagTexts(profile.Candidate)}
	for _, photo := range photos {
		shown.Photos = append(shown.Photos, photo.ID)
	}
	return shown, nil
}

// version is a short fingerprint of what is shown. The same things always give the same
// text, and any change gives another one. So an approval can prove what the moderator saw,
// and nothing has to be saved.
//
// Go idea: JSON only gets the fields that start with a capital, so flags is left out. It
// writes a map in alphabetical order, so the text doesn't change by itself.
func (r reviewed) version() (string, error) {
	text, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:]), nil
}

// writeReviewError answers when a review can't be shown.
func writeReviewError(w http.ResponseWriter, id pgtype.UUID, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "Review not found.")
		return
	}
	httpx.WriteServerError(w, "profile review failed", fmt.Errorf("review %s: %w", id, err))
}
