package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const (
	usersPageSize  = 50
	shortestSearch = 3 // so nobody can page through everyone
)

// searchUsers answers GET /api/v1/admin/users.
func (s service) searchUsers(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	search := cleanSearch(r.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) < shortestSearch { // letters, not bytes
		httpx.WriteFieldError(w, "search", "Please enter at least 3 characters.")
		return
	}
	// If the search is not an ID, id stays empty and matches nobody.
	var id pgtype.UUID
	_ = id.Scan(search)

	q := db.New(s.Pool)
	total, err := q.CountUsers(r.Context(), db.CountUsersParams{ID: id, Search: search})
	if err != nil {
		httpx.WriteServerError(w, "users not counted", err)
		return
	}
	rows, err := q.SearchUsers(r.Context(), db.SearchUsersParams{
		ID: id, Search: search, PageSize: usersPageSize, Skip: (page - 1) * usersPageSize,
	})
	if err != nil {
		httpx.WriteServerError(w, "users not searched", err)
		return
	}
	list := []map[string]any{}
	for _, row := range rows {
		user := map[string]any{
			"id": row.ID, "email": row.Email, "type": row.Type, "firstName": row.FirstName, "lastName": row.LastName,
			"state": accountState(row.DeletedAt),
		}
		if row.RepresentativeFirstName.Valid {
			user["firstName"], user["lastName"] = row.RepresentativeFirstName, row.RepresentativeLastName
		}
		list = append(list, user)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": list, "meta": map[string]int64{"page": page, "pageSize": usersPageSize, "total": total},
	})
}

// getUser answers GET /api/v1/admin/users/{id}.
func (s service) getUser(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	var id pgtype.UUID
	if id.Scan(r.PathValue("id")) != nil {
		writeUserError(w, id, pgx.ErrNoRows)
		return
	}
	q := db.New(s.Pool)
	user, err := readUser(r.Context(), q, id)
	if err != nil {
		writeUserError(w, id, err)
		return
	}
	// This comes before the answer, so nobody sees a user without a record of it.
	err = q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{AdminID: caller.ID, Action: userViewed, Target: id.String()})
	if err != nil {
		writeUserError(w, id, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, user)
}

// readUser collects what every admin may see of a user. Leave out anything more private,
// such as the date of birth, because Support sees this too.
func readUser(ctx context.Context, q *db.Queries, id pgtype.UUID) (map[string]any, error) {
	row, err := q.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	user := map[string]any{
		"id": id, "email": row.Email, "type": row.Type, "firstName": row.FirstName, "lastName": row.LastName,
		"state": accountState(row.DeletedAt), "createdAt": row.CreatedAt.Time.UTC(), "country": row.Country,
		"candidate": nil, "representative": nil,
	}
	if row.CandidateID.Valid {
		representatives, err := readRepresentatives(ctx, q, row.CandidateID)
		if err != nil {
			return nil, err
		}
		user["candidate"] = map[string]any{
			"id": row.CandidateID, "gender": row.Gender, "age": profiles.AgeOn(time.Now().UTC(), row.DateOfBirth.Time),
			"city": row.City, "verificationStatus": row.VerificationStatus, "approvalStatus": row.ApprovalStatus,
			"discoverable": row.Discoverable, "representatives": representatives,
		}
	}
	if row.RepresentativeFirstName.Valid {
		user["firstName"], user["lastName"] = row.RepresentativeFirstName, row.RepresentativeLastName
		var managed any // null when they manage no profile
		if row.ManagedID.Valid {
			managed = map[string]any{
				"id": row.ManagedID, "accountId": row.ManagedAccountID, "firstName": row.ManagedFirstName,
				"role": row.Role, "relationship": row.Relationship,
			}
		}
		user["representative"] = map[string]any{
			"verificationStatus": row.RepresentativeVerificationStatus, "candidate": managed,
		}
	}
	return user, nil
}

// readRepresentatives lists who manages a profile or waits for the candidate to confirm.
func readRepresentatives(ctx context.Context, q *db.Queries, candidate pgtype.UUID) ([]map[string]any, error) {
	rows, err := q.ListRepresentatives(ctx, candidate)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, row := range rows {
		if !row.AccountID.Valid { // an invitation that nobody has accepted yet
			continue
		}
		list = append(list, map[string]any{
			"accountId": row.AccountID, "firstName": row.FirstName, "lastName": row.LastName,
			"role": row.Role, "relationship": row.Relationship, "status": row.Status,
		})
	}
	return list, nil
}

// writeUserError answers when a user can't be shown.
func writeUserError(w http.ResponseWriter, id pgtype.UUID, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "User not found.")
		return
	}
	httpx.WriteServerError(w, "user not shown", fmt.Errorf("account %s: %w", id, err))
}

// cleanSearch removes characters that Postgres can't read, and extra spaces.
func cleanSearch(text string) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
	return strings.Join(strings.Fields(text), " ")
}

// accountState says whether the account still exists. M7 adds more states.
func accountState(deletedAt pgtype.Timestamptz) string {
	if deletedAt.Valid {
		return "deleted"
	}
	return "active"
}
