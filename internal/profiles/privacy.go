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
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"whoCanInvite": profile.Candidate.WhoCanInvite})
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
