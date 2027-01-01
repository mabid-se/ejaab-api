package admin

import (
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// The actions in the audit log. To record one, call AddAuditEntry in the same
// transaction as the action.
const (
	loggedIn         = "logged_in"
	adminAdded       = "admin_added"
	adminRoleChanged = "admin_role_changed"
	adminRemoved     = "admin_removed"
	settingChanged   = "setting_changed"
	optionAdded      = "option_added"
	optionChanged    = "option_changed"
	identityViewed   = "identity_viewed"
	identityApproved = "identity_approved"
	identityRejected = "identity_rejected"
	selfieViewed     = "selfie_viewed"
	profileApproved  = "profile_approved"
	profileRejected  = "profile_rejected"
	userViewed       = "user_viewed"

	chatImageViewed   = "chat_image_viewed"
	chatImageApproved = "chat_image_approved"
	chatImageRejected = "chat_image_rejected"
)

var allActions = []string{
	loggedIn, adminAdded, adminRoleChanged, adminRemoved, settingChanged, optionAdded, optionChanged,
	identityViewed, identityApproved, identityRejected, selfieViewed, profileApproved, profileRejected,
	userViewed, chatImageViewed, chatImageApproved, chatImageRejected,
}

const auditPageSize = 50

// auditJSON is one entry as the dashboard sees it.
type auditJSON struct {
	ID        pgtype.UUID    `json:"id"`
	CreatedAt time.Time      `json:"createdAt"`
	Admin     auditAdminJSON `json:"admin"`
	Action    string         `json:"action"`
	Target    pgtype.Text    `json:"target"` // null when empty, like the two values
	OldValue  pgtype.Text    `json:"oldValue"`
	NewValue  pgtype.Text    `json:"newValue"`
}

// auditAdminJSON is the admin who did it.
type auditAdminJSON struct {
	ID    pgtype.UUID `json:"id"`
	Email string      `json:"email"`
}

// listAuditLog answers GET /api/v1/admin/audit-log.
func (s service) listAuditLog(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	filters, ok := readAuditFilters(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	total, err := q.CountAuditEntries(r.Context(), db.CountAuditEntriesParams{
		ByAdmin: filters.ByAdmin, OnlyAction: filters.OnlyAction, Since: filters.Since, Before: filters.Before,
	})
	if err != nil {
		httpx.WriteServerError(w, "audit log not counted", err)
		return
	}
	rows, err := q.ListAuditEntries(r.Context(), filters)
	if err != nil {
		httpx.WriteServerError(w, "audit log not listed", err)
		return
	}
	entries := []auditJSON{}
	for _, row := range rows {
		entries = append(entries, auditJSON{
			ID: row.ID, CreatedAt: row.CreatedAt.Time.UTC(), Admin: auditAdminJSON{row.AdminID, row.Email},
			Action: row.Action, Target: row.Target, OldValue: row.OldValue, NewValue: row.NewValue,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": entries, "meta": map[string]int64{"page": filters.Skip/auditPageSize + 1, "pageSize": auditPageSize, "total": total},
	})
}

// readAuditFilters reads the page and the filters from the address. An empty
// one is not used. If one is wrong, it sends a 400 error and returns false.
func readAuditFilters(w http.ResponseWriter, r *http.Request) (db.ListAuditEntriesParams, bool) {
	filters := db.ListAuditEntriesParams{PageSize: auditPageSize}
	query := r.URL.Query()
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return filters, false
	}
	filters.Skip = (page - 1) * auditPageSize
	if text := query.Get("adminId"); text != "" {
		if err := filters.ByAdmin.Scan(text); err != nil {
			httpx.WriteFieldError(w, "adminId", "This admin ID is not valid.")
			return filters, false
		}
	}
	if text := query.Get("action"); text != "" {
		if !slices.Contains(allActions, text) {
			httpx.WriteFieldError(w, "action", "Please choose an action.")
			return filters, false
		}
		filters.OnlyAction = pgtype.Text{String: text, Valid: true}
	}
	for _, field := range []string{"from", "to"} {
		text := query.Get(field)
		if text == "" {
			continue
		}
		day, err := time.Parse(time.DateOnly, text) // midnight in UTC
		if err != nil {
			httpx.WriteFieldError(w, field, "Please enter a date such as 2026-12-31.")
			return filters, false
		}
		if field == "from" {
			filters.Since = pgtype.Timestamptz{Time: day, Valid: true}
		} else {
			// Up to the start of the next day, so the last day is included.
			filters.Before = pgtype.Timestamptz{Time: day.AddDate(0, 0, 1), Valid: true}
		}
	}
	return filters, true
}
