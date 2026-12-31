package matching

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

// OpenProfile answers GET /api/v1/candidates/{id}: another candidate, as this user may see
// them. Never log who opened whose profile.
func OpenProfile(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		viewer, ok := ReadVerified(w, r, pool, accountID, profiles.Browse)
		if !ok {
			return
		}
		queries := db.New(pool)
		id, err := findViewable(r, queries, viewer.ID)
		if errors.Is(err, ErrNotAvailable) {
			WriteNotAvailable(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		people, err := listPeople(r.Context(), queries, viewer.ID, []pgtype.UUID{id})
		if err != nil {
			WriteReadError(w, err)
			return
		}
		one := people[0] // candidates are never really deleted, so there is always one
		profile, err := profiles.ReadForOthers(r.Context(), queries, one.Candidate, one.city, one.hidden)
		if err != nil {
			WriteReadError(w, err)
			return
		}
		photos := []map[string]any{} // not nil, so the apps never receive null
		for _, photoID := range one.photos {
			photo, err := one.photo(r.Context(), bucket, photoID)
			if err != nil {
				WriteReadError(w, err)
				return
			}
			photos = append(photos, photo)
		}
		_, err = CheckInvitation(r.Context(), queries, viewer.ID, one.ID)
		var refused CannotInvite
		if err != nil && !errors.As(err, &refused) && !errors.Is(err, ErrNotAvailable) {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		canInvite := err == nil
		chatReaders, err := ReadChatReaders(r.Context(), queries, []pgtype.UUID{one.ID})
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		phone, err := readPhone(r.Context(), queries, viewer.ID, one)
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		profile["id"], profile["photos"], profile["shortlisted"] = one.ID, photos, one.shortlisted
		profile["relation"], profile["canInvite"] = one.relation, canInvite
		profile["chatReaders"], profile["phone"] = chatReaders[one.ID], phone
		httpx.WriteJSON(w, http.StatusOK, profile)
	}
}

// ReadVerified reads the candidate of a user who must be verified and, as a representative,
// have this permission. Otherwise it sends the error and returns false.
func ReadVerified(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, permission string) (candidate db.Candidate, ok bool) {
	candidate, err := profiles.ReadCandidate(r.Context(), pool, accountID, permission)
	if err != nil {
		profiles.WriteChangeError(w, r, pool, accountID, err)
		return candidate, false
	}
	needed, isRepresentative, err := accounts.VerificationNeeded(r.Context(), db.New(pool), accountID)
	if err != nil {
		httpx.WriteServerError(w, "verification not read", err)
		return candidate, false
	}
	if len(needed) > 0 {
		verification.WriteNotVerified(w, needed, isRepresentative)
		return candidate, false
	}
	return candidate, true
}

// ErrNotAvailable is the same for everybody whom the viewer may not open.
var ErrNotAvailable = errors.New("the viewer may not open this profile")

// findViewable returns the ID in the address, or ErrNotAvailable if this viewer may not open
// that profile. It doesn't say why, so nobody can find out that they were blocked.
func findViewable(r *http.Request, queries *db.Queries, viewerID pgtype.UUID) (id pgtype.UUID, err error) {
	if id.Scan(r.PathValue("id")) != nil { // not written like an ID
		return id, ErrNotAvailable
	}
	viewable, err := queries.IsViewable(r.Context(), db.IsViewableParams{ViewerID: viewerID, CandidateID: id})
	if err == nil && !viewable {
		err = ErrNotAvailable
	}
	return id, err
}

// WriteNotAvailable answers in the same way for every reason (DEC-015).
func WriteNotAvailable(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "This profile is no longer available to you.")
}
