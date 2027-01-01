// Package chat is the chat between two connected candidates. Never log a message, or who
// talks to whom.
package chat

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const pageSize = 20

// member is the candidate who uses a chat.
type member struct {
	candidateID pgtype.UUID
	needed      []string // who must still verify, as in accounts.VerificationNeeded
}

// readMember reads the candidate of this user. Reading a chat works without verification,
// because it is their own history. Otherwise it sends the error and returns false.
func readMember(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) (member, bool) {
	candidate, err := profiles.ReadCandidate(r.Context(), pool, accountID, profiles.OnlyCandidate)
	if errors.Is(err, profiles.ErrOnlyCandidate) { // representatives come with M6-04
		httpx.WriteError(w, http.StatusForbidden, "You do not have permission to do this.")
		return member{}, false
	}
	if err != nil {
		profiles.WriteChangeError(w, r, pool, accountID, err)
		return member{}, false
	}
	needed, _, err := accounts.VerificationNeeded(r.Context(), db.New(pool), accountID)
	if err != nil {
		httpx.WriteServerError(w, "verification not read", err)
		return member{}, false
	}
	return member{candidate.ID, needed}, true
}

// List answers GET /api/v1/chats.
func List(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, pool, accountID)
		if !ok {
			return
		}
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		queries := db.New(pool)
		total, err := queries.CountChats(r.Context(), me.candidateID)
		if err != nil {
			httpx.WriteServerError(w, "chats not counted", err)
			return
		}
		chats, err := readChats(r.Context(), queries, bucket, me, db.ListChatsParams{PageSize: pageSize, Skip: (page - 1) * pageSize})
		if err != nil {
			matching.WriteReadError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": chats, "meta": map[string]int64{"page": page, "pageSize": pageSize, "total": total},
		})
	}
}

// Get answers GET /api/v1/chats/{id}.
func Get(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, pool, accountID)
		if !ok {
			return
		}
		queries := db.New(pool)
		id, _, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		chats, err := readChats(r.Context(), queries, bucket, me, db.ListChatsParams{ID: id, PageSize: 1})
		if err != nil {
			matching.WriteReadError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, chats[0]) // a chat is never deleted, so there is always one
	}
}

// findChat returns the chat in the address and the other person in it. If it is not a chat of
// this member, it sends the error and returns false.
func findChat(w http.ResponseWriter, r *http.Request, queries *db.Queries, me member) (id, otherID pgtype.UUID, ok bool) {
	err := id.Scan(r.PathValue("id"))
	if err != nil { // not written like an ID
		err = pgx.ErrNoRows
	} else {
		otherID, err = queries.GetOtherCandidate(r.Context(), db.GetOtherCandidateParams{ChatID: id, CandidateID: me.candidateID})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "Chat not found.")
		return id, otherID, false
	}
	if err != nil {
		httpx.WriteServerError(w, "chat not read", err)
		return id, otherID, false
	}
	return id, otherID, true
}

// readChats returns chats as this member sees them. There is no card when they can't open the
// profile now: then only the first name stays, and nothing says why.
func readChats(ctx context.Context, queries *db.Queries, bucket storage.Bucket, me member, which db.ListChatsParams) ([]map[string]any, error) {
	which.CandidateID = me.candidateID
	rows, err := queries.ListChats(ctx, which)
	if err != nil {
		return nil, err
	}
	hasCard := func(row db.ListChatsRow) bool { return row.IsViewable && len(me.needed) == 0 }
	var ids []pgtype.UUID
	for _, row := range rows {
		if hasCard(row) {
			ids = append(ids, row.OtherCandidateID)
		}
	}
	cards, err := matching.ReadCards(ctx, queries, bucket, me.candidateID, ids)
	if err != nil {
		return nil, err
	}
	chats := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		status, card, last := "ended", map[string]any(nil), map[string]any(nil)
		if row.IsOpen {
			status = "open"
		}
		if hasCard(row) { // the cards have the same order as these rows
			card, cards = cards[0], cards[1:]
		}
		if row.MessageID.Valid {
			last = messageFor(me.candidateID, db.Message{
				ID: row.MessageID, CandidateID: row.MessageCandidateID, Text: row.MessageText.String, CreatedAt: row.MessageCreatedAt,
			})
		}
		chats = append(chats, map[string]any{
			"id": row.ChatID, "status": status, "name": row.FirstName, "candidate": card,
			"lastMessage": last, "unread": row.Unread,
		})
	}
	return chats, nil
}
