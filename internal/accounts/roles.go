package accounts

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// rolePermissions says what a representative may do at first in each role (DEC-046).
var rolePermissions = map[string][]string{
	"full_manager": profiles.Permissions,
	"assistant":    {"browse", "shortlist"},
	"wali":         {"read_conversations"}, // only reads, and can't be adjusted (DEC-036)
}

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
	var name any // stays null in the JSON while the link is open
	if row.FirstName.Valid {
		name = fullName(row.FirstName, row.LastName)
	}
	return map[string]any{
		"id": row.ID, "name": name, "relationship": row.Relationship,
		"role": row.Role, "permissions": row.Permissions, "status": row.Status,
	}
}

// ChangeRepresentative answers PATCH /api/v1/profile/representatives/{id}.
func ChangeRepresentative(notifier notify.Service, readersChanged ReadersChanged) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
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
		var before, changed db.ListRepresentativesRow
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			var err error
			before, err = findRepresentative(ctx, tx, candidate.ID, r.PathValue("id"))
			if err != nil {
				return profiles.Change{}, err
			}
			changed = before
			changed.Role, changed.Permissions, err = newRole(before.Role, before.Permissions, body.Role, body.Permissions)
			if err != nil || changed.Role == before.Role && slices.Equal(changed.Permissions, before.Permissions) {
				return profiles.Change{}, err
			}
			return profiles.Change{Action: "role_changed"},
				db.New(tx).SaveRole(ctx, db.SaveRoleParams{ID: changed.ID, Role: changed.Role, Permissions: changed.Permissions})
		})
		if err != nil {
			writeRepresentativeError(w, r, notifier.Pool, accountID, err)
			return
		}
		if chatReader(before) != chatReader(changed) {
			readersChanged(r.Context(), accountID)
		}
		httpx.WriteJSON(w, http.StatusOK, readLink(changed))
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
