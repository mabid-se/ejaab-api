package profiles

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// GetPrivacy answers GET /api/v1/profile/privacy. The settings are not part of
// GET /api/v1/profile, because only the candidate may ever see them.
func GetPrivacy(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		profile, err := db.New(pool).GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "privacy settings not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"whoCanInvite": profile.Candidate.WhoCanInvite,
			"photos": map[string]any{
				"albumVisibility":   profile.Candidate.AlbumVisibility,
				"blurUntilAccepted": profile.Candidate.BlurUntilAccepted,
			},
		})
	}
}

// SetWhoCanInvite answers PUT /api/v1/profile/privacy/invitations.
func SetWhoCanInvite(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ WhoCanInvite string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			// Unlike the answers in a profile, this one can't be empty. The database
			// has the same list.
			if !slices.Contains([]string{"anyone_verified", "meets_mandatory"}, body.WhoCanInvite) {
				return wrongAnswer{"whoCanInvite", optionProblem}
			}
			return db.New(tx).SaveWhoCanInvite(ctx, db.SaveWhoCanInviteParams{
				ID: candidate.ID, WhoCanInvite: body.WhoCanInvite,
			})
		})
	}
}

// visibilityLevels says who can see something, from most to least open. The
// database has the same list.
var visibilityLevels = []string{"verified_users", "accepted_connections", "only_me"}

// SetPhotoPrivacy answers PUT /api/v1/profile/privacy/photos.
func SetPhotoPrivacy(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			AlbumVisibility   string
			BlurUntilAccepted *bool // nil when left out, so photos never lose their blur by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if !slices.Contains(visibilityLevels, body.AlbumVisibility) {
				return wrongAnswer{"albumVisibility", optionProblem}
			}
			if body.BlurUntilAccepted == nil {
				return wrongAnswer{"blurUntilAccepted", optionProblem}
			}
			// The levels of single photos stay as they are: photoVisibility makes sure
			// that the stricter one counts.
			return db.New(tx).SavePhotoPrivacy(ctx, db.SavePhotoPrivacyParams{
				ID: candidate.ID, AlbumVisibility: body.AlbumVisibility, BlurUntilAccepted: *body.BlurUntilAccepted,
			})
		})
	}
}
