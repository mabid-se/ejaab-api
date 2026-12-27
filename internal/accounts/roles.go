package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// rolePermissions says what a representative may do at first in each role (DEC-046).
var rolePermissions = map[string][]string{
	"full_manager": profiles.Permissions,
	"assistant":    {"browse", "shortlist"},
	"wali":         {"read_conversations"}, // only reads, and can't be adjusted (DEC-036)
}

var (
	errNoSuchRepresentative = errors.New("the profile has no representative with this ID")
	errWrongRole            = errors.New("not a role")
	errWrongPermissions     = errors.New("these permissions can't be given")
)

// ListRepresentatives answers GET /api/v1/profile/representatives.
func ListRepresentatives(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		list := []map[string]any{} // not nil, so the apps never receive null
		// This changes nothing, but ChangeProfile knows who the candidate is.
		err := profiles.ChangeProfile(r.Context(), pool, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			rows, err := db.New(tx).ListRepresentatives(ctx, candidate.ID)
			for _, row := range rows {
				list = append(list, readLink(row))
			}
			return err
		})
		if err != nil {
			profiles.WriteChangeError(w, r, pool, accountID, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": list, "meta": map[string]int{"page": 1, "pageSize": len(list), "total": len(list)},
		})
	}
}

// readLink is a representative as their candidate sees them.
func readLink(row db.ListRepresentativesRow) map[string]any {
	return map[string]any{
		"id": row.ID, "name": fullName(row.FirstName, row.LastName), "relationship": row.Relationship,
		"role": row.Role, "permissions": row.Permissions,
	}
}

// ChangeRepresentative answers PATCH /api/v1/profile/representatives/{id}.
func ChangeRepresentative(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// Both stay nil when they are left out. An empty list is not nil: it takes away
		// every permission.
		var body struct {
			Role        *string
			Permissions []string
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		var changed db.ListRepresentativesRow
		err := profiles.ChangeProfile(r.Context(), pool, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			rows, err := db.New(tx).ListRepresentatives(ctx, candidate.ID)
			if err != nil {
				return err
			}
			var id pgtype.UUID
			isThis := func(row db.ListRepresentativesRow) bool { return row.ID == id }
			if id.Scan(r.PathValue("id")) != nil || !slices.ContainsFunc(rows, isThis) {
				return errNoSuchRepresentative
			}
			changed = rows[slices.IndexFunc(rows, isThis)]
			changed.Role, changed.Permissions, err = newRole(changed.Role, changed.Permissions, body.Role, body.Permissions)
			if err != nil {
				return err
			}
			return db.New(tx).SaveRole(ctx, db.SaveRoleParams{ID: id, Role: changed.Role, Permissions: changed.Permissions})
		})
		switch {
		case err == nil:
			httpx.WriteJSON(w, http.StatusOK, readLink(changed))
		case errors.Is(err, errNoSuchRepresentative):
			httpx.WriteError(w, http.StatusNotFound, "Representative not found.")
		case errors.Is(err, errWrongRole):
			httpx.WriteFieldError(w, "role", "Please choose a role.")
		case errors.Is(err, errWrongPermissions):
			httpx.WriteFieldError(w, "permissions", "Please choose from the options.")
		default:
			profiles.WriteChangeError(w, r, pool, accountID, err)
		}
	}
}

// newRole returns the role and permissions after a change. sentRole and sent are nil
// when the candidate didn't send them. Another role brings its own permissions, unless
// the candidate sends them too.
func newRole(role string, permissions []string, sentRole *string, sent []string) (string, []string, error) {
	if sentRole == nil && sent == nil {
		return "", nil, errWrongRole // nothing was chosen
	}
	if sentRole != nil && *sentRole != role {
		role = *sentRole
		if rolePermissions[role] == nil {
			return "", nil, errWrongRole
		}
		permissions = rolePermissions[role]
	}
	if sent == nil {
		return role, permissions, nil
	}

	unknown := func(permission string) bool { return !slices.Contains(profiles.Permissions, permission) }
	if role == "wali" || slices.ContainsFunc(sent, unknown) ||
		slices.Contains(sent, "send_messages") && !slices.Contains(sent, "read_conversations") {
		return "", nil, errWrongPermissions
	}
	// Going through the full list gives each permission once, always in the same order.
	permissions = []string{}
	for _, permission := range profiles.Permissions {
		if slices.Contains(sent, permission) {
			permissions = append(permissions, permission)
		}
	}
	return role, permissions, nil
}
