package admin

import (
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

const (
	badRole  = "Please choose a role."
	notFound = "Admin not found."
)

var (
	errLoggedOut  = errors.New("the caller is no longer logged in")
	errNotAllowed = errors.New("the caller may no longer manage admins")
)

// adminJSON is one admin as the dashboard sees them.
type adminJSON struct {
	ID    pgtype.UUID `json:"id"`
	Email string      `json:"email"`
	Role  string      `json:"role"`
}

// listAdmins answers GET /api/v1/admin/admins.
func (s service) listAdmins(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	rows, err := db.New(s.Pool).ListAdmins(r.Context())
	if err != nil {
		httpx.WriteServerError(w, "admins not listed", err)
		return
	}
	admins := []adminJSON{}
	for _, row := range rows {
		// Go idea: two structs with the same fields can be converted like this.
		admins = append(admins, adminJSON(row))
	}
	// There are few admins, so all of them are on page 1.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": admins, "meta": map[string]int{"page": 1, "pageSize": len(admins), "total": len(admins)},
	})
}

// addAdmin answers POST /api/v1/admin/admins.
func (s service) addAdmin(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var body struct{ Email, Role string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	email, ok := auth.CleanEmail(body.Email)
	if !ok {
		httpx.WriteFieldError(w, "email", auth.BadEmail)
		return
	}
	if !slices.Contains(allRoles, body.Role) {
		httpx.WriteFieldError(w, "role", badRole)
		return
	}
	var added adminJSON
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.AddAdmin(r.Context(), db.AddAdminParams{Email: email, Role: body.Role})
		if err != nil {
			return err
		}
		added = adminJSON(row)
		// An admin who was removed by hand in the database can still have logins.
		if err := q.DeleteAdminLogins(r.Context(), row.ID); err != nil {
			return err
		}
		if err := q.DeleteAdminSessions(r.Context(), row.ID); err != nil {
			return err
		}
		return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
			AdminID: caller.ID, Action: adminAdded, Target: row.Email, NewValue: row.Role,
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteFieldError(w, "email", "This person is already an admin.")
		return
	}
	if err != nil {
		httpx.WriteServerError(w, "admin not added", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, added)
}

// changeRole answers PATCH /api/v1/admin/admins/{id}.
func (s service) changeRole(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var body struct{ Role string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !slices.Contains(allRoles, body.Role) {
		httpx.WriteFieldError(w, "role", badRole)
		return
	}
	var changed adminJSON
	ok := s.changeAdmin(w, r, caller, func(q *db.Queries, id pgtype.UUID) error {
		oldRole, err := q.GetAdminRole(r.Context(), id)
		if err != nil {
			return err
		}
		row, err := q.ChangeAdminRole(r.Context(), db.ChangeAdminRoleParams{ID: id, Role: body.Role})
		if err != nil {
			return err
		}
		changed = adminJSON(row)
		if row.Role == oldRole {
			return nil // nothing changed, so there is nothing to record
		}
		return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
			AdminID: caller.ID, Action: adminRoleChanged, Target: row.Email, OldValue: oldRole, NewValue: row.Role,
		})
	})
	if ok {
		httpx.WriteJSON(w, http.StatusOK, changed)
	}
}

// removeAdmin answers DELETE /api/v1/admin/admins/{id}. It is a soft delete
// (DEC-076): the row stays, but the admin is logged out everywhere.
func (s service) removeAdmin(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	ok := s.changeAdmin(w, r, caller, func(q *db.Queries, id pgtype.UUID) error {
		// This order matters. A login that finishes right now locks its login row
		// and then the admin's row. Taking them in the same order can't get stuck,
		// and deleting the sessions last also deletes the one it just made.
		if err := q.DeleteAdminLogins(r.Context(), id); err != nil {
			return err
		}
		removed, err := q.RemoveAdmin(r.Context(), id)
		if err != nil {
			return err
		}
		if err := q.DeleteAdminSessions(r.Context(), id); err != nil {
			return err
		}
		return q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
			AdminID: caller.ID, Action: adminRemoved, Target: removed.Email, OldValue: removed.Role,
		})
	})
	if ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

// changeAdmin runs change in a transaction, for the admin whose ID is in the
// address. If it can't, it sends the error and returns false.
func (s service) changeAdmin(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow,
	change func(q *db.Queries, id pgtype.UUID) error) bool {
	var id pgtype.UUID
	if err := id.Scan(r.PathValue("id")); err != nil { // the {id} part of the address
		httpx.WriteError(w, http.StatusNotFound, notFound)
		return false
	}
	// With the lock below, this keeps at least one Super Admin: the caller.
	if id == caller.ID {
		httpx.WriteError(w, http.StatusConflict, "You cannot change or remove yourself. Please ask another Super Admin.")
		return false
	}
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.LockAdmins(r.Context()); err != nil {
			return err
		}
		// Check the caller again: while this request waited for the lock, another
		// Super Admin may have removed them or changed their role.
		caller, err := q.GetLoggedInAdmin(r.Context(), auth.HashToken(auth.BearerToken(r)))
		if errors.Is(err, pgx.ErrNoRows) {
			return errLoggedOut
		}
		if err != nil {
			return err
		}
		if !slices.Contains(permissionsOf(caller.Role), manageAdmins) {
			return errNotAllowed
		}
		return change(q, id)
	})
	switch {
	case errors.Is(err, errLoggedOut):
		auth.WriteLogInAgain(w)
	case errors.Is(err, errNotAllowed):
		writeNotAllowed(w)
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, notFound)
	case err != nil:
		httpx.WriteServerError(w, "admin not changed", err)
	}
	return err == nil
}
