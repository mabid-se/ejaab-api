// Package chat is the chat between two connected candidates, in which their representatives
// can take part under their own name. Never log a message, or who talks to whom.
package chat

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

const pageSize = 20

// The status of a chat, as one side sees it. It can be read in every status.
const (
	statusOpen    = "open"
	statusPaused  = "paused"  // the other person is not verified or not approved now
	statusEnded   = "ended"   // the connection ended, or one blocked the other
	statusDeleted = "deleted" // the other person is deleted
)

// statusOf works out the status. The order matters: deleted wins over all others, and after
// the end nothing says that the other person is unavailable too.
func statusOf(other db.GetOtherStateRow) string {
	switch {
	case other.IsDeleted:
		return statusDeleted
	case !other.IsConnected:
		return statusEnded
	case !other.IsLive:
		return statusPaused
	}
	return statusOpen
}

// member is a user of a chat: the candidate, or a representative who may read the chats.
type member struct {
	candidateID pgtype.UUID // whose side they are on
	accountID   pgtype.UUID
	isCandidate bool
	needed      []string // who must still verify, as in accounts.VerificationNeeded
	maySend     bool     // has the permission for it. The candidate always has
	mayOpen     bool     // the same for opening profiles
}

// canWrite says if this user may write in the chats that are open.
func (m member) canWrite() bool { return m.maySend && len(m.needed) == 0 }

// readMember reads who this user is in their chats. A candidate reads without verification,
// because it is their own history. A representative needs the permission, and both must be
// verified (DEC-049). Otherwise it sends the error and returns false.
func readMember(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID) (member, bool) {
	candidate, err := profiles.ReadCandidate(r.Context(), pool, accountID, profiles.ReadConversations)
	if err != nil {
		profiles.WriteChangeError(w, r, pool, accountID, err)
		return member{}, false
	}
	queries := db.New(pool)
	needed, isRepresentative, err := accounts.VerificationNeeded(r.Context(), queries, accountID)
	if err != nil {
		httpx.WriteServerError(w, "verification not read", err)
		return member{}, false
	}
	me := member{candidateID: candidate.ID, accountID: accountID, isCandidate: !isRepresentative, needed: needed, maySend: true, mayOpen: true}
	if !isRepresentative {
		return me, true
	}
	if len(needed) > 0 {
		verification.WriteNotVerified(w, needed, true)
		return member{}, false
	}
	permissions, err := queries.GetPermissions(r.Context(), db.GetPermissionsParams{CandidateID: candidate.ID, AccountID: accountID})
	if errors.Is(err, pgx.ErrNoRows) { // removed at this moment
		err = profiles.ErrNoProfile
	}
	if err != nil {
		profiles.WriteChangeError(w, r, pool, accountID, err)
		return member{}, false
	}
	me.maySend = slices.Contains(permissions, profiles.SendMessages)
	me.mayOpen = slices.Contains(permissions, profiles.Browse)
	return me, true
}

// List answers GET /api/v1/chats.
func List(live *Live, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, live.pool, accountID)
		if !ok {
			return
		}
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		archived := r.URL.Query().Get("archived")
		if archived != "" && archived != "true" && archived != "false" {
			httpx.WriteFieldError(w, "archived", "Please choose true or false.")
			return
		}
		total, err := db.New(live.pool).CountChats(r.Context(), db.CountChatsParams{
			AccountID: accountID, CandidateID: me.candidateID, Archived: archived == "true",
		})
		if err != nil {
			httpx.WriteServerError(w, "chats not counted", err)
			return
		}
		chats, err := readChats(r.Context(), live, bucket, me, db.ListChatsParams{
			Archived: archived == "true", PageSize: pageSize, Skip: (page - 1) * pageSize,
		})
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
func Get(live *Live, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		me, ok := readMember(w, r, live.pool, accountID)
		if !ok {
			return
		}
		queries := db.New(live.pool)
		id, _, ok := findChat(w, r, queries, me)
		if !ok {
			return
		}
		chats, err := readChats(r.Context(), live, bucket, me, db.ListChatsParams{ID: id, PageSize: 1})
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
// profile now: then only the first name stays, or "Deleted member". chatReaders is about the
// other side, without names. The last messages count as delivered now.
func readChats(ctx context.Context, live *Live, bucket storage.Bucket, me member, which db.ListChatsParams) ([]map[string]any, error) {
	queries := db.New(live.pool)
	which.CandidateID, which.AccountID = me.candidateID, me.accountID
	rows, err := queries.ListChats(ctx, which)
	if err != nil {
		return nil, err
	}
	hasCard := func(row db.ListChatsRow) bool { return row.IsViewable && me.mayOpen && len(me.needed) == 0 }
	var ids, others, messageIDs, chatIDs []pgtype.UUID
	var newest int64 // the newest message of all these chats
	for _, row := range rows {
		others = append(others, row.OtherCandidateID)
		if row.MessageID.Valid {
			messageIDs = append(messageIDs, row.MessageID)
			chatIDs = append(chatIDs, row.ChatID)
			newest = max(newest, row.MessagePosition.Int64)
		}
		if hasCard(row) {
			ids = append(ids, row.OtherCandidateID)
		}
	}
	cards, err := matching.ReadCards(ctx, queries, bucket, me.candidateID, ids)
	if err != nil {
		return nil, err
	}
	chatReaders, err := matching.ReadChatReaders(ctx, queries, others)
	if err != nil {
		return nil, err
	}
	senders, err := readSenders(ctx, queries, messageIDs...)
	if err != nil {
		return nil, err
	}
	pictures, err := live.readPictures(ctx, queries, messageIDs...)
	if err != nil {
		return nil, err
	}
	chats := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		status := statusOf(db.GetOtherStateRow{IsDeleted: row.IsDeleted, IsLive: row.IsLive, IsConnected: row.IsConnected})
		isOpen := status == statusOpen
		name, readers := row.FirstName, chatReaders[row.OtherCandidateID]
		if status == statusDeleted {
			name, readers = "Deleted member", []string{} // their representatives can't read it any more either
		}
		var card, last map[string]any
		canWrite := isOpen && me.canWrite()
		if hasCard(row) { // the cards have the same order as these rows
			card, cards = cards[0], cards[1:]
		}
		if row.MessageID.Valid {
			last = messageFor(me, db.Message{
				ID: row.MessageID, CandidateID: row.MessageCandidateID, AccountID: row.MessageAccountID,
				Text: row.MessageText, CreatedAt: row.MessageCreatedAt,
				Position: row.MessagePosition, OpenedAt: row.MessageOpenedAt, Edited: row.MessageEdited.Bool,
			}, details{
				wrote: senders, pictures: pictures, receipts: db.ChatReceipt{DeliveredPosition: row.DeliveredPosition, ShowsRead: row.ShowsRead},
				canWrite: canWrite, now: live.Now(),
			})
		}
		var presence any // null when hidden or the chat is not open, and nothing says which
		if isOpen && row.OnlineStatus {
			presence = live.presenceOf(row.OtherAccountID, row.LastSeenAt)
		}
		chats = append(chats, map[string]any{
			"id": row.ChatID, "status": status, "name": name, "candidate": card,
			"chatReaders": readers, "canSend": canWrite,
			"presence": presence, "lastMessage": last, "unread": row.Unread, "archived": row.IsArchived,
		})
	}
	live.loaded(ctx, me, chatIDs, newest)
	return chats, nil
}
