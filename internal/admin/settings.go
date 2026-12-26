package admin

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// settingJSON is one platform setting as the dashboard sees it.
type settingJSON struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toSettingJSON(row db.Setting) settingJSON {
	return settingJSON{row.Key, row.Value, row.UpdatedAt.Time.UTC()}
}

// listSettings answers GET /api/v1/admin/settings.
func (s service) listSettings(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	rows, err := db.New(s.Pool).ListSettings(r.Context())
	if err != nil {
		httpx.WriteServerError(w, "settings not listed", err)
		return
	}
	list := []settingJSON{}
	for _, row := range rows {
		list = append(list, toSettingJSON(row))
	}
	// There are few settings, so all of them are on page 1.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": list, "meta": map[string]int{"page": 1, "pageSize": len(list), "total": len(list)},
	})
}

// changeSetting answers PUT /api/v1/admin/settings/{key}.
func (s service) changeSetting(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var body struct{ Value string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	var saved db.Setting
	var problem string
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		old, err := q.LockSetting(r.Context(), r.PathValue("key"))
		if err != nil {
			return err
		}
		saved = old
		problem = settings.Problem(old.Key, body.Value)
		if problem != "" || body.Value == old.Value {
			return nil // nothing to save, so there is nothing to record
		}
		saved, err = q.ChangeSetting(r.Context(), db.ChangeSettingParams{Key: old.Key, Value: body.Value})
		if err != nil {
			return err
		}
		return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
			AdminID: caller.ID, Action: settingChanged, Target: old.Key, OldValue: old.Value, NewValue: saved.Value,
		})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "Setting not found.")
	case err != nil:
		httpx.WriteServerError(w, "setting not changed", err)
	case problem != "":
		httpx.WriteFieldError(w, "value", problem)
	default:
		httpx.WriteJSON(w, http.StatusOK, toSettingJSON(saved))
	}
}
