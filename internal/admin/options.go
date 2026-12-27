package admin

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/options"
)

// getOptionList answers GET /api/v1/admin/option-lists/{list}.
func (s service) getOptionList(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	options.WriteList(w, r, s.Pool, true)
}

// addOption answers POST /api/v1/admin/option-lists/{list}/options.
func (s service) addOption(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	list := r.PathValue("list")
	if options.Levels[list] == 0 {
		httpx.WriteError(w, http.StatusNotFound, "Not found.")
		return
	}
	// Go idea: a pointer stays nil when the field is not sent, so we can tell
	// "not sent" from an empty text or 0.
	var body struct {
		Name     string
		ParentID *string
		Position *int32
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	name, problem := options.CleanName(list, body.ParentID == nil, body.Name)
	if problem != "" {
		httpx.WriteFieldError(w, "name", problem)
		return
	}
	position := int32(100)
	if body.Position != nil {
		position = *body.Position
	}
	if !goodPosition(position) {
		writeBadPosition(w)
		return
	}
	var parent db.Option // stays empty for the first level
	if body.ParentID != nil {
		var err error
		parent, err = s.findParent(r, list, *body.ParentID)
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteFieldError(w, "parentId", "Please choose where this option belongs.")
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "parent option not read", err)
			return
		}
	}

	var added db.Option
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		added, err = q.AddOption(r.Context(), db.AddOptionParams{
			List: list, ParentID: parent.ID, Name: name, Position: position,
		})
		if err != nil {
			return err
		}
		return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
			AdminID: caller.ID, Action: optionAdded, Target: optionPlace(added, parent.Name), NewValue: describeOption(added),
		})
	})
	if err != nil {
		writeOptionNotSaved(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toOptionJSON(added, nil))
}

// findParent returns the first-level option that a new option goes under. The
// error is ErrNoRows if nothing in this list can go there.
func (s service) findParent(r *http.Request, list, idText string) (db.Option, error) {
	var id pgtype.UUID
	if options.Levels[list] < 2 || id.Scan(idText) != nil {
		return db.Option{}, pgx.ErrNoRows
	}
	parent, err := db.New(s.Pool).GetOption(r.Context(), id)
	if err != nil {
		return db.Option{}, err
	}
	if parent.List != list || parent.ParentID.Valid {
		return db.Option{}, pgx.ErrNoRows
	}
	return parent, nil
}

// changeOption answers PATCH /api/v1/admin/options/{id}.
func (s service) changeOption(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var id pgtype.UUID
	if id.Scan(r.PathValue("id")) != nil {
		httpx.WriteError(w, http.StatusNotFound, "Not found.")
		return
	}
	var body struct {
		Name     *string
		Position *int32
		Hidden   *bool
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.Position != nil && !goodPosition(*body.Position) {
		writeBadPosition(w)
		return
	}
	var saved db.Option
	var children []db.Option
	var problem string
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.LockOption(r.Context(), id)
		if err != nil {
			return err
		}
		old := row.Option
		saved = old
		if body.Name != nil {
			saved.Name, problem = options.CleanName(old.List, !old.ParentID.Valid, *body.Name)
			if problem != "" {
				return nil
			}
		}
		if body.Position != nil {
			saved.Position = *body.Position
		}
		if body.Hidden != nil {
			saved.Hidden = *body.Hidden
		}
		if saved != old { // otherwise there is nothing to save or record
			saved, err = q.ChangeOption(r.Context(), db.ChangeOptionParams{
				ID: id, Name: saved.Name, Position: saved.Position, Hidden: saved.Hidden,
			})
			if err != nil {
				return err
			}
			err = q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
				AdminID: caller.ID, Action: optionChanged, Target: optionPlace(old, row.ParentName),
				OldValue: describeOption(old), NewValue: describeOption(saved),
			})
			if err != nil {
				return err
			}
		}
		children, err = q.ListChildren(r.Context(), id)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "Not found.")
	case err != nil:
		writeOptionNotSaved(w, err)
	case problem != "":
		httpx.WriteFieldError(w, "name", problem)
	default:
		httpx.WriteJSON(w, http.StatusOK, toOptionJSON(saved, children))
	}
}

func goodPosition(position int32) bool { return position >= 0 && position <= 10000 }

func writeBadPosition(w http.ResponseWriter) {
	httpx.WriteFieldError(w, "position", "Please enter a whole number from 0 to 10000.")
}

// writeOptionNotSaved answers when the database refused an option. The unique
// index finds a used name, also when two admins save it at the same moment.
func writeOptionNotSaved(w http.ResponseWriter, err error) {
	// Go idea: errors.As looks for an error of this type inside err and copies it
	// to refused, so we can read its details.
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.ConstraintName == "options_name" {
		httpx.WriteError(w, http.StatusConflict, "This option already exists.")
		return
	}
	httpx.WriteServerError(w, "option not saved", err)
}

// toOptionJSON returns one option with everything under it, as the dashboard sees
// it.
func toOptionJSON(option db.Option, children []db.Option) options.Option {
	option.ParentID = pgtype.UUID{} // Tree needs it at the top
	return options.Tree(append([]db.Option{option}, children...), true)[0]
}

// optionPlace says in the audit log which option it was: "profession: IT > Data
// analyst".
func optionPlace(option db.Option, parentName string) string {
	if parentName == "" {
		return option.List + ": " + option.Name
	}
	return option.List + ": " + parentName + " > " + option.Name
}

// describeOption is the old or new value in the audit log.
func describeOption(option db.Option) string {
	state := "shown"
	if option.Hidden {
		state = "hidden"
	}
	return fmt.Sprintf("%s, position %d, %s", option.Name, option.Position, state)
}
