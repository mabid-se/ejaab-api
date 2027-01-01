package invitations

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
)

const historyPageSize = 50

// ListHistory answers GET /api/v1/invitations/history. What may be in it is decided in the
// view invitation_history. Never log an entry.
func ListHistory(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		list(pool, historyPageSize, func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error) {
			total, err := queries.CountInvitationHistory(ctx, db.CountInvitationHistoryParams{CandidateID: candidateID, AccountID: accountID})
			if err != nil {
				return nil, 0, err
			}
			rows, err := queries.ListInvitationHistory(ctx, db.ListInvitationHistoryParams{
				CandidateID: candidateID, AccountID: accountID, PageSize: historyPageSize, Skip: skip,
			})
			entries := []map[string]any{} // not nil, so the apps never receive null
			for _, row := range rows {
				var by, other any // stay null when there is nobody to show
				if row.ByName != "" {
					by = map[string]any{"name": row.ByName, "isCandidate": row.ByCandidate}
				}
				if row.OtherID.Valid {
					other = map[string]any{"id": row.OtherID, "firstName": row.OtherName}
				}
				entries = append(entries, map[string]any{
					"at": row.CreatedAt.Time.UTC(), "action": row.Action, "by": by, "candidate": other,
				})
			}
			return map[string]any{"data": entries}, total, err
		})(w, r, accountID)
	}
}
