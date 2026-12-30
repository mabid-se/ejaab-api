package matching

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// filter is one search filter as the apps send it: a preference without a level.
type filter struct {
	Field  string
	Values []string
	// Pointers stay nil when a side is left out or null. They are not whole numbers yet,
	// so 25.5 gets the message about the range.
	Min, Max *float64
}

// searchField is a field that search can filter on.
type searchField struct {
	// privacy is the name of the privacy choice about this answer, or "" if nobody can
	// hide it. Whoever hides the answer is not found (M2-15).
	privacy string
	// unverified says whether unverified users can filter on it too. Any other filter would
	// tell them more than their blurred cards do (M4-03).
	unverified bool
	// set puts a filter that is already checked in the search.
	set func(search *db.SearchCandidatesParams, f filter)
}

// searchFields are all the fields that search offers. All their answers are visible to
// verified users until someone hides them. Movement and madhhab are not here: they are
// hidden by default, so almost nobody would be found.
var searchFields = map[string]searchField{
	"age": {"", true, func(search *db.SearchCandidatesParams, f filter) {
		search.MinAge, search.MaxAge = wholeNumber(f.Min), wholeNumber(f.Max)
	}},
	"heightCm": {"height", false, func(search *db.SearchCandidatesParams, f filter) {
		search.MinHeight, search.MaxHeight = wholeNumber(f.Min), wholeNumber(f.Max)
	}},
	"maritalStatus":  {"maritalStatus", false, func(search *db.SearchCandidatesParams, f filter) { search.MaritalStatuses = f.Values }},
	"sect":           {"sect", false, func(search *db.SearchCandidatesParams, f filter) { search.Sects = f.Values }},
	"practice":       {"practice", false, func(search *db.SearchCandidatesParams, f filter) { search.Practices = f.Values }},
	"prayer":         {"prayer", false, func(search *db.SearchCandidatesParams, f filter) { search.Prayers = f.Values }},
	"hijab":          {"hijab", false, func(search *db.SearchCandidatesParams, f filter) { search.Hijabs = f.Values }},
	"beard":          {"beard", false, func(search *db.SearchCandidatesParams, f filter) { search.Beards = f.Values }},
	"halalDiet":      {"halalDiet", false, func(search *db.SearchCandidatesParams, f filter) { search.HalalDiets = f.Values }},
	"revert":         {"revert", false, func(search *db.SearchCandidatesParams, f filter) { search.Reverts = f.Values }},
	"smoking":        {"smoking", false, func(search *db.SearchCandidatesParams, f filter) { search.Smoking = f.Values }},
	"nationality":    {"nationalities", false, func(search *db.SearchCandidatesParams, f filter) { search.Nationalities = f.Values }},
	"country":        {"residence", true, func(search *db.SearchCandidatesParams, f filter) { search.Countries = f.Values }},
	"city":           {"residence", true, func(search *db.SearchCandidatesParams, f filter) { search.Cities = f.Values }},
	"educationLevel": {"education", false, func(search *db.SearchCandidatesParams, f filter) { search.EducationLevels = f.Values }},
	"fieldOfStudy":   {"education", false, func(search *db.SearchCandidatesParams, f filter) { search.FieldsOfStudy = f.Values }},
	"profession":     {"profession", true, func(search *db.SearchCandidatesParams, f filter) { search.Professions = f.Values }},
	"language":       {"languages", false, func(search *db.SearchCandidatesParams, f filter) { search.Languages = f.Values }},
}

// wholeNumber turns one side of a checked range into what the database reads: NULL when it
// is empty.
func wholeNumber(side *float64) pgtype.Int4 {
	if side == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*side), Valid: true}
}
