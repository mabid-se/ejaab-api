package invitations

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// ListConnections answers GET /api/v1/connections.
func ListConnections(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return list(pool, pageSize, func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error) {
		total, err := queries.CountConnections(ctx, candidateID)
		if err != nil {
			return nil, 0, err
		}
		connections, err := readConnections(ctx, queries, bucket, db.ListConnectionsParams{CandidateID: candidateID, PageSize: pageSize, Skip: skip})
		return map[string]any{"data": connections}, total, err
	})
}

// readConnections returns connections as one of the two people sees them.
func readConnections(ctx context.Context, queries *db.Queries, bucket storage.Bucket, which db.ListConnectionsParams) ([]map[string]any, error) {
	rows, err := queries.ListConnections(ctx, which)
	if err != nil {
		return nil, err
	}
	var ids []pgtype.UUID
	for _, row := range rows {
		ids = append(ids, row.OtherCandidateID)
	}
	cards, err := matching.ReadCards(ctx, queries, bucket, which.CandidateID, ids)
	if err != nil {
		return nil, err
	}
	connections := []map[string]any{} // not nil, so the apps never receive null
	for i, row := range rows {        // the cards have the same order
		connections = append(connections, map[string]any{
			"id": row.ID, "chatId": row.ChatID, "candidate": cards[i], "connectedAt": row.CreatedAt.Time.UTC(),
		})
	}
	return connections, nil
}
