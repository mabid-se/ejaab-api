package admin

import (
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// The six roles (DEC-103). The database accepts only these.
const (
	superAdmin          = "super_admin"
	plainAdmin          = "admin"
	seniorModerator     = "senior_moderator"
	moderator           = "moderator"
	verificationOfficer = "verification_officer"
	support             = "support"
)

var allRoles = []string{superAdmin, plainAdmin, seniorModerator, moderator, verificationOfficer, support}

// permission is one thing that an admin may do.
//
// Go idea: this is a new type made from string. It stops us from passing a role
// where a permission is needed.
type permission string

const (
	viewIDDocuments   permission = "view_id_documents"
	reviewIdentity    permission = "review_identity"
	reviewProfiles    permission = "review_profiles"
	viewReportedChats permission = "view_reported_chats"
	viewSectReports   permission = "view_sect_reports"
	warnUsers         permission = "warn_users" // also 7-day restrictions
	banUsers          permission = "ban_users"  // also 30-day suspensions
	reviewAppeals     permission = "review_appeals"
	viewUserActivity  permission = "view_user_activity"
	viewUsers         permission = "view_users"
	openSafetyArchive permission = "open_safety_archive"
	manageSettings    permission = "manage_settings"
	manageOptionLists permission = "manage_option_lists"
	hardDelete        permission = "hard_delete"
	manageAdmins      permission = "manage_admins"
	viewAuditLog      permission = "view_audit_log"
)

// matrix says which roles have each permission. It is a copy of the table in
// ADMIN_DASHBOARD.md §2, in the same order.
var matrix = []struct {
	permission permission
	roles      []string
}{
	{viewIDDocuments, []string{superAdmin, plainAdmin, verificationOfficer}},
	{reviewIdentity, []string{superAdmin, plainAdmin, verificationOfficer}},
	{reviewProfiles, []string{superAdmin, plainAdmin, seniorModerator, moderator}},
	{viewReportedChats, []string{superAdmin, plainAdmin, seniorModerator, moderator}},
	{viewSectReports, []string{superAdmin, plainAdmin, seniorModerator}},
	{warnUsers, []string{superAdmin, plainAdmin, seniorModerator, moderator}},
	{banUsers, []string{superAdmin, plainAdmin, seniorModerator}},
	{reviewAppeals, []string{superAdmin, plainAdmin, seniorModerator}},
	{viewUserActivity, []string{superAdmin, plainAdmin, seniorModerator, moderator}},
	{viewUsers, []string{superAdmin, plainAdmin, seniorModerator, moderator, verificationOfficer, support}},
	{openSafetyArchive, []string{superAdmin, plainAdmin, seniorModerator}},
	{manageSettings, []string{superAdmin, plainAdmin}},
	{manageOptionLists, []string{superAdmin, plainAdmin}},
	{hardDelete, []string{superAdmin}},
	{manageAdmins, []string{superAdmin}},
	{viewAuditLog, []string{superAdmin, plainAdmin}}, // from the M1-15 spec
}

// permissionsOf returns everything a role may do.
func permissionsOf(role string) []permission {
	allowed := []permission{} // an empty list, so the app never receives null
	for _, row := range matrix {
		if slices.Contains(row.roles, role) {
			allowed = append(allowed, row.permission)
		}
	}
	return allowed
}

// adminHandler is a handler that also gets the logged-in admin.
type adminHandler func(w http.ResponseWriter, r *http.Request, admin db.GetLoggedInAdminRow)

// forAdmin protects an endpoint for logged-in admins of any role. It reads the
// admin from the database on every request, so a changed role counts at once.
func (s service) forAdmin(next adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		admin, err := db.New(s.Pool).GetLoggedInAdmin(r.Context(), auth.HashToken(auth.BearerToken(r)))
		if errors.Is(err, pgx.ErrNoRows) {
			auth.WriteLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "admin token not checked", err)
			return
		}
		next(w, r, admin)
	}
}

// me answers GET /api/v1/admin/me.
func me(w http.ResponseWriter, r *http.Request, admin db.GetLoggedInAdminRow) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"email": admin.Email, "role": admin.Role, "permissions": permissionsOf(admin.Role),
	})
}

// requires protects an endpoint for admins whose role has the permission.
// Every admin endpoint except "me", "home" and the login must use it.
func (s service) requires(needed permission, next adminHandler) http.HandlerFunc {
	return s.forAdmin(func(w http.ResponseWriter, r *http.Request, admin db.GetLoggedInAdminRow) {
		if !slices.Contains(permissionsOf(admin.Role), needed) {
			writeNotAllowed(w)
			return
		}
		next(w, r, admin)
	})
}

// writeNotAllowed refuses an admin whose role lacks the permission.
func writeNotAllowed(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusForbidden, "You do not have permission to do this.")
}
