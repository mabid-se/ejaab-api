package matching

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// PreviewMandatory answers POST /api/v1/profile/preferences/{field}/effect. It only reads.
// Never log the preference or the numbers.
func PreviewMandatory(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, preference, ok := profiles.ReadMandatory(w, r, pool, accountID)
		if !ok {
			return
		}
		queries := db.New(pool)
		saved, err := queries.ListPreferences(r.Context(), candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "preferences not read", err)
			return
		}
		others, err := listOthers(r.Context(), queries, candidate)
		if err != nil {
			httpx.WriteServerError(w, "people to compare with not read", err)
			return
		}
		effect, suggestPreferred := effectOf(matchable{Candidate: candidate, preferences: saved}, preference, others, time.Now().UTC())
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"effect": effect, "suggestPreferred": suggestPreferred})
	}
}

// effectOf says in words how many people a new Mandatory preference hides, and whether so
// few remain that Preferred is better. It counts only the people whom the viewer's other
// Mandatory preferences leave.
func effectOf(viewer matchable, preference db.Preference, others []matchable, today time.Time) (effect string, suggestPreferred bool) {
	total, hidden := 0, 0
	for _, other := range others {
		// The new preference replaces the one that the viewer has for this field.
		missedNow := false
		for _, field := range missedMandatory(viewer, other, today) {
			missedNow = missedNow || field != preference.Field
		}
		if missedNow {
			continue
		}
		total++
		if compare(viewer, other, preference, today).fit == conflict {
			hidden++
		}
	}
	switch {
	case total < 20:
		// Even "few remain" could give away the hidden answer of someone, so say nothing.
		return "unknown", false
	case hidden*4 < total:
		effect = "few"
	case hidden*2 <= total:
		effect = "some"
	default:
		effect = "most"
	}
	return effect, total-hidden < 10
}

// optionFields says which preference field compares the options of each list.
var optionFields = map[string]string{
	"city": "city", "education_level": "educationLevel", "field_of_study": "fieldOfStudy",
	"profession": "profession", "language": "language",
}

// listOthers reads everyone whom this candidate could find, with their answers but without
// their preferences.
func listOthers(ctx context.Context, queries *db.Queries, viewer db.Candidate) ([]matchable, error) {
	candidates, err := queries.ListOthers(ctx, db.ListOthersParams{ViewerGender: viewer.Gender, ViewerID: viewer.ID})
	if err != nil {
		return nil, err
	}
	return withOptions(ctx, queries, candidates)
}

func idsOf(candidates []db.Candidate) []pgtype.UUID {
	var ids []pgtype.UUID
	for _, candidate := range candidates {
		ids = append(ids, candidate.ID)
	}
	return ids
}

// withOptions adds what these candidates chose from the lists, in the same order.
func withOptions(ctx context.Context, queries *db.Queries, candidates []db.Candidate) ([]matchable, error) {
	chosen, err := queries.ListOptionsToCompare(ctx, idsOf(candidates))
	if err != nil {
		return nil, err
	}
	optionsOf := map[pgtype.UUID]map[string][]string{}
	for _, option := range chosen {
		if optionsOf[option.CandidateID] == nil {
			optionsOf[option.CandidateID] = map[string][]string{}
		}
		options, field := optionsOf[option.CandidateID], optionFields[option.List]
		options[field] = append(options[field], option.ID.String())
		if option.ParentID.Valid {
			options[field] = append(options[field], option.ParentID.String())
		}
	}
	var people []matchable
	for _, candidate := range candidates {
		people = append(people, matchable{Candidate: candidate, options: optionsOf[candidate.ID]})
	}
	return people, nil
}
