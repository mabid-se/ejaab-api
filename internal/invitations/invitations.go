package invitations

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const pageSize = 20

// ListSent answers GET /api/v1/invitations/sent.
func ListSent(pool *pgxpool.Pool, bucket storage.Bucket, now func() time.Time) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return list(pool, pageSize, func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error) {
		total, err := queries.CountSentInvitations(ctx, candidateID)
		if err != nil {
			return nil, 0, err
		}
		invitations, err := readSent(ctx, queries, bucket, db.ListSentInvitationsParams{SenderID: candidateID, PageSize: pageSize, Skip: skip})
		if err != nil {
			return nil, 0, err
		}
		left, err := leftToday(ctx, pool, candidateID, now())
		return map[string]any{"data": invitations, "leftToday": left}, total, err
	})
}

// ListReceived answers GET /api/v1/invitations/received.
func ListReceived(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return list(pool, pageSize, func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error) {
		total, err := queries.CountReceivedInvitations(ctx, candidateID)
		if err != nil {
			return nil, 0, err
		}
		invitations, err := readReceived(ctx, queries, bucket, db.ListReceivedInvitationsParams{RecipientID: candidateID, PageSize: pageSize, Skip: skip})
		return map[string]any{"data": invitations}, total, err
	})
}

// list answers with one page of size entries. read returns the answer without its "meta",
// and how many entries there are on all pages.
func list(pool *pgxpool.Pool, size int64,
	read func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error),
) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := matching.ReadVerified(w, r, pool, accountID, profiles.SendInvitations)
		if !ok {
			return
		}
		writePage(w, r, pool, size, candidate.ID, read)
	}
}

// writePage answers with the page in the address, for a candidate who may read it.
func writePage(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, size int64, candidateID pgtype.UUID,
	read func(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID, skip int64) (map[string]any, int64, error),
) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	answer, total, err := read(r.Context(), db.New(pool), candidateID, (page-1)*size)
	if err != nil {
		matching.WriteReadError(w, err)
		return
	}
	answer["meta"] = map[string]int64{"page": page, "pageSize": size, "total": total}
	httpx.WriteJSON(w, http.StatusOK, answer)
}

// readSent returns invitations as their sender sees them. Someone who is not available to
// the sender any more has no card. Nothing says why, unless they found a match.
func readSent(ctx context.Context, queries *db.Queries, bucket storage.Bucket, which db.ListSentInvitationsParams) ([]map[string]any, error) {
	rows, err := queries.ListSentInvitations(ctx, which)
	if err != nil {
		return nil, err
	}
	var ids []pgtype.UUID
	for _, row := range rows {
		if hasCard(row.ShownStatus) {
			ids = append(ids, row.RecipientID)
		}
	}
	cards, err := matching.ReadCards(ctx, queries, bucket, which.SenderID, ids)
	if err != nil {
		return nil, err
	}
	// By ID, because someone can be in the list twice: expired, and invited once more.
	// Go idea: a map with keys of type any can be read with the ID as it is in the card.
	cardOf := map[any]map[string]any{}
	for _, card := range cards {
		cardOf[card["id"]] = card
	}
	invitations := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		card := map[string]any(nil)
		if hasCard(row.ShownStatus) {
			card = cardOf[row.RecipientID]
		}
		invitations = append(invitations, map[string]any{
			"id": row.ID, "status": row.ShownStatus, "candidate": card,
			"sentBy": sentBy(row.Representative, row.Relationship), "sentAt": row.CreatedAt.Time.UTC(),
			"note": row.Note,
		})
	}
	return invitations, nil
}

// hasCard says whether the sender sees who was invited.
func hasCard(shownStatus string) bool { return shownStatus == "pending" || shownStatus == "expired" }

// readReceived returns invitations as their recipient sees them. A closed one has no card, and
// doesn't say who reads the chats.
func readReceived(ctx context.Context, queries *db.Queries, bucket storage.Bucket, which db.ListReceivedInvitationsParams) ([]map[string]any, error) {
	rows, err := queries.ListReceivedInvitations(ctx, which)
	if err != nil {
		return nil, err
	}
	var ids []pgtype.UUID
	for _, row := range rows {
		if row.Status == "pending" {
			ids = append(ids, row.SenderID)
		}
	}
	cards, err := matching.ReadCards(ctx, queries, bucket, which.RecipientID, ids)
	if err != nil {
		return nil, err
	}
	chatReaders, err := matching.ReadChatReaders(ctx, queries, ids)
	if err != nil {
		return nil, err
	}
	invitations := []map[string]any{}
	for _, row := range rows {
		card, readers := map[string]any(nil), []string{}
		if row.Status == "pending" { // the cards have the same order as these rows
			card, cards = cards[0], cards[1:]
			readers = chatReaders[row.SenderID]
		}
		invitations = append(invitations, map[string]any{
			"id": row.ID, "status": row.Status, "candidate": card,
			"sentBy": sentBy(row.Representative, row.Relationship), "sentAt": row.CreatedAt.Time.UTC(),
			"note": row.Note, "chatReaders": readers,
		})
	}
	return invitations, nil
}

// sentBy describes the representative who sent an invitation. It is null for the candidate.
func sentBy(name, relationship string) any {
	if name == "" {
		return nil
	}
	return map[string]string{"name": name, "relationship": relationship}
}
