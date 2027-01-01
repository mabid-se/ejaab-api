package admin

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const imagesPageSize = 50

// The chat images that wait for a moderator (M6-06). A moderator sees only the image. Nothing here
// may say whose it is, or what else is in the chat (DEC-206).

// listChatImages answers GET /api/v1/admin/chat-images.
func (s service) listChatImages(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	total, err := q.CountWaitingImages(r.Context())
	if err != nil {
		httpx.WriteServerError(w, "chat images not counted", err)
		return
	}
	rows, err := q.ListWaitingImages(r.Context(), db.ListWaitingImagesParams{
		PageSize: imagesPageSize, Skip: (page - 1) * imagesPageSize,
	})
	if err != nil {
		httpx.WriteServerError(w, "chat images not listed", err)
		return
	}
	list := []map[string]any{} // not nil, so the dashboard never receives null
	for _, row := range rows {
		list = append(list, map[string]any{"id": row.MessageID, "sentAt": row.SentAt.Time.UTC()})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": list, "meta": map[string]int64{"page": page, "pageSize": imagesPageSize, "total": total},
	})
}

// getChatImage answers GET /api/v1/admin/chat-images/{id}.
func (s service) getChatImage(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readImageID(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	image, err := q.GetWaitingImage(r.Context(), id)
	if err != nil {
		writeImageError(w, err)
		return
	}
	link, err := s.chatImages.Link(r.Context(), image.File.String())
	if err != nil {
		profiles.WriteStorageError(w, "link to a chat image not made", err)
		return
	}
	// This comes before the answer, so nobody sees an image without a record of it.
	err = q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{AdminID: caller.ID, Action: chatImageViewed, Target: id.String()})
	if err != nil {
		writeImageError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "url": link, "sentAt": image.SentAt.Time.UTC()})
}

// decideChatImage answers POST /api/v1/admin/chat-images/{id}/approve and /reject.
func (s service) decideChatImage(approved bool) adminHandler {
	action := chatImageRejected
	if approved {
		action = chatImageApproved
	}
	return func(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
		id, ok := readImageID(w, r)
		if !ok {
			return
		}
		err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
			q := db.New(tx)
			if err := chat.DecideImage(r.Context(), q, id, caller.ID, approved); err != nil {
				return err
			}
			return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{AdminID: caller.ID, Action: action, Target: id.String()})
		})
		if err != nil {
			writeImageError(w, err)
			return
		}
		s.live.ImageDecided(r.Context(), s.notifier, id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// readImageID reads the image's ID from the address. If it is wrong, it sends a 404 error and
// returns false.
func readImageID(w http.ResponseWriter, r *http.Request) (id pgtype.UUID, ok bool) {
	if id.Scan(r.PathValue("id")) != nil {
		writeImageError(w, pgx.ErrNoRows)
		return id, false
	}
	return id, true
}

// writeImageError answers when a chat image can't be shown or decided.
func writeImageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "Image not found.")
	case errors.Is(err, chat.ErrAlreadyDecided):
		httpx.WriteError(w, http.StatusConflict, "This was already decided.")
	default:
		httpx.WriteServerError(w, "chat image not shown or decided", err)
	}
}
