// Package options holds the lists that users choose from, such as professions.
// Admins change them through internal/admin.
package options

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// Levels says which lists there are, and whether each has one or two levels. The
// migration that creates the table has the same names.
var Levels = map[string]int{
	"education_level": 1,
	"field_of_study":  2,
	"profession":      2,
	"language":        1,
	"city":            2,
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// CleanName removes the spaces around a name. It also says what is wrong with the
// name, or "" if it can be saved.
func CleanName(list string, firstLevel bool, name string) (clean, problem string) {
	clean = strings.TrimSpace(name)
	// A control character, such as a line break, can't be seen in a list. Postgres
	// can't even save one of them.
	if clean == "" || utf8.RuneCountInString(clean) > 80 || strings.ContainsFunc(clean, unicode.IsControl) {
		return clean, "Please enter a name of up to 80 characters."
	}
	if list == "city" && firstLevel && !countryCode.MatchString(clean) {
		return clean, "Please enter a two-letter country code, such as PK."
	}
	return clean, ""
}

// Option is one option with everything under it, as the apps see it.
//
// Go idea: "omitempty" leaves a nil field out of the JSON. Only admins get the
// position and hidden, and pointers can be nil while 0 and false still count.
type Option struct {
	ID       pgtype.UUID `json:"id"`
	Name     string      `json:"name"`
	Position *int32      `json:"position,omitempty"`
	Hidden   *bool       `json:"hidden,omitempty"`
	Children []Option    `json:"children"`
}

// Tree puts the second level under the first. The rows must come from
// ListOptions, so parents are first. Users don't get hidden options, nor anything
// under them.
func Tree(rows []db.Option, forAdmin bool) []Option {
	tree := []Option{}
	places := map[pgtype.UUID]int{} // where each first-level option is in the tree
	for _, row := range rows {
		if row.Hidden && !forAdmin {
			continue
		}
		option := Option{ID: row.ID, Name: row.Name, Children: []Option{}}
		if forAdmin {
			option.Position, option.Hidden = &row.Position, &row.Hidden
		}
		if !row.ParentID.Valid {
			places[row.ID] = len(tree)
			tree = append(tree, option)
		} else if place, ok := places[row.ParentID]; ok {
			tree[place].Children = append(tree[place].Children, option)
		}
	}
	return tree
}

// WriteList answers with a whole list.
func WriteList(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, forAdmin bool) {
	list := r.PathValue("list")
	if Levels[list] == 0 { // a name that is not in the map gives 0
		httpx.WriteError(w, http.StatusNotFound, "Not found.")
		return
	}
	rows, err := db.New(pool).ListOptions(r.Context(), list)
	if err != nil {
		httpx.WriteServerError(w, "options not listed", err)
		return
	}
	tree := Tree(rows, forAdmin)
	// The apps need the whole list to choose from, so all of it is on page 1.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": tree, "meta": map[string]int{"page": 1, "pageSize": len(tree), "total": len(tree)},
	})
}

// Get answers GET /api/v1/option-lists/{list}.
func Get(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, _ pgtype.UUID) {
		WriteList(w, r, pool, false)
	}
}
