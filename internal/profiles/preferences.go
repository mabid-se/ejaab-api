package profiles

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// preferenceField says what a preference about one field may hold. Only one of
// values, countries, list, lowest with highest, and ownAnswer is set.
type preferenceField struct {
	values          []string // the answers to choose from
	countries       bool     // country codes
	list            string   // options from this list
	lowest, highest float64  // a range between these numbers
	// ownAnswer is set when M4 compares both people's own answers. It returns the
	// candidate's own answer to the question.
	//
	// Go idea: a field can hold a function, just like a number or a text.
	ownAnswer     func(candidate db.Candidate) pgtype.Text
	onlyPreferred bool // it can't be Mandatory (FR-MAT-003)
}

// preferenceFields are all the fields that can have a preference. The database
// has the same list of names.
var preferenceFields = map[string]preferenceField{
	"maritalStatus": {values: maritalStatuses},
	"sect":          {values: sects},
	"movement":      {values: slices.Concat(movements["sunni"], movements["shia"]), onlyPreferred: true},
	"madhhab":       {values: madhhabs, onlyPreferred: true},
	"practice":      {values: practices},
	"prayer":        {values: prayers},
	"hijab":         {values: hijabs},
	"beard":         {values: []string{"true", "false"}},
	"halalDiet":     {values: halalDiets},
	"revert":        {values: []string{"true", "false"}},
	"smoking":       {values: smokingAnswers},

	"nationality":    {countries: true},
	"country":        {countries: true},
	"city":           {list: "city"},
	"educationLevel": {list: "education_level"},
	"fieldOfStudy":   {list: "field_of_study"},
	"profession":     {list: "profession"},
	"language":       {list: "language"},

	"age":      {lowest: 18, highest: 100},
	"heightCm": {lowest: 120, highest: 230},

	"livingArrangement": {ownAnswer: func(c db.Candidate) pgtype.Text { return c.LivingArrangement }},
	"relocation":        {ownAnswer: func(c db.Candidate) pgtype.Text { return c.Relocation }},
	"futureChildren":    {ownAnswer: func(c db.Candidate) pgtype.Text { return c.FutureChildren }},
	"partnerCareer":     {ownAnswer: func(c db.Candidate) pgtype.Text { return c.PartnerCareer }},
	"existingChildren":  {ownAnswer: func(c db.Candidate) pgtype.Text { return c.AcceptPartnerWithChildren }},
	"familyRole":        {ownAnswer: func(c db.Candidate) pgtype.Text { return c.FamilyRole }, onlyPreferred: true},
	"marriageTimeline":  {ownAnswer: func(c db.Candidate) pgtype.Text { return c.MarriageTimeline }, onlyPreferred: true},
}

// preferenceInput is a preference as the apps send it.
type preferenceInput struct {
	Level  string
	Values []string
	// Pointers stay nil when a side is left out or null. They are not whole
	// numbers yet, so 25.5 gets the message about the range.
	Min, Max *float64
}

// ListPreferences answers GET /api/v1/profile/preferences.
func ListPreferences(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		rows, err := queries.ListPreferences(r.Context(), profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "preferences not read", err)
			return
		}
		limit, err := settings.MaxMandatoryPreferences(r.Context(), pool)
		if err != nil {
			httpx.WriteServerError(w, "limit on Mandatory preferences not read", err)
			return
		}
		list := []map[string]any{} // not nil, so the apps never receive null
		for _, row := range rows {
			preference := map[string]any{"field": row.Field, "level": row.Level}
			if row.AcceptedValues != nil {
				preference["values"] = row.AcceptedValues
			}
			if row.Minimum.Valid || row.Maximum.Valid {
				preference["min"], preference["max"] = row.Minimum, row.Maximum
			}
			list = append(list, preference)
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": list, "maxMandatory": limit, "meta": map[string]int{"page": 1, "pageSize": len(list), "total": len(list)},
		})
	}
}

// SetPreference answers PUT /api/v1/profile/preferences/{field}.
func SetPreference(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		name := r.PathValue("field")
		if _, known := preferenceFields[name]; !known {
			httpx.WriteError(w, http.StatusNotFound, "Not found.")
			return
		}
		var body preferenceInput
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if body.Level == "" {
			body.Level = "preferred" // Mandatory hides people, so it must be a clear choice (DEC-185)
		}
		changePreference(w, r, notifier, accountID, name, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			preference, err := newPreference(ctx, tx, candidate, name, body)
			if err != nil {
				return err
			}
			if body.Level == "mandatory" {
				if err := checkMandatoryLimit(ctx, tx, candidate.ID, name); err != nil {
					return err
				}
			}
			return db.New(tx).SavePreference(ctx, db.SavePreferenceParams(preference))
		})
	}
}

// ReadMandatory reads the Mandatory preference that a user is thinking about, for the field
// in the address, and whose preference it would be. It saves nothing. If something is
// wrong, it answers what, as SetPreference does, and returns false.
func ReadMandatory(
	w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID,
) (candidate db.Candidate, preference db.Preference, ok bool) {
	name := r.PathValue("field")
	if _, known := preferenceFields[name]; !known {
		httpx.WriteError(w, http.StatusNotFound, "Not found.")
		return candidate, preference, false
	}
	var body preferenceInput
	if !httpx.ReadJSON(w, r, &body) {
		return candidate, preference, false
	}
	body.Level = "mandatory" // the question is always about Mandatory
	candidate, err := ReadCandidate(r.Context(), pool, accountID, EditProfile)
	if err == nil {
		preference, err = newPreference(r.Context(), pool, candidate, name, body)
	}
	if err != nil {
		WriteChangeError(w, r, pool, accountID, err)
		return candidate, preference, false
	}
	return candidate, preference, true
}

// newPreference checks a preference and returns it as the database saves it.
func newPreference(
	ctx context.Context, conn db.DBTX, candidate db.Candidate, name string, input preferenceInput,
) (db.Preference, error) {
	// Only what this kind of field needs is filled in. The rest stays NULL.
	preference := db.Preference{CandidateID: candidate.ID, Field: name, Level: input.Level}
	if err := checkPreference(name, candidate.Gender, input); err != nil {
		return preference, err
	}
	field := preferenceFields[name]
	switch {
	case field.ownAnswer != nil:
		if !field.ownAnswer(candidate).Valid {
			return preference, conflict("Please answer this question about yourself first.")
		}
	case field.list != "":
		ids, err := preferredOptions(ctx, conn, candidate.ID, name, input.Values)
		if err != nil {
			return preference, err
		}
		preference.AcceptedValues = ids
	case field.highest > 0:
		preference.Minimum, preference.Maximum = wholeNumber(input.Min), wholeNumber(input.Max)
	default:
		for _, value := range input.Values { // a value that is sent twice is saved once
			if !slices.Contains(preference.AcceptedValues, value) {
				preference.AcceptedValues = append(preference.AcceptedValues, value)
			}
		}
	}
	return preference, nil
}

// changePreference changes the preference about one field and answers 204, or says what
// is wrong. Saving the same preference again is not a change.
func changePreference(
	w http.ResponseWriter, r *http.Request, notifier notify.Service, accountID pgtype.UUID, field string,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) {
	saveChange(w, r, notifier, accountID, EditProfile, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error) {
		before, err := db.New(tx).ListPreferences(ctx, candidate.ID)
		if err != nil {
			return Change{}, err
		}
		if err := save(ctx, tx, candidate); err != nil {
			return Change{}, err
		}
		after, err := db.New(tx).ListPreferences(ctx, candidate.ID)
		if err != nil || reflect.DeepEqual(before, after) {
			return Change{}, err
		}
		return Change{"preferences_changed", []string{field}}, nil
	})
}

// checkMandatoryLimit returns a conflict if the candidate can't make this field
// Mandatory because too many others already are. A field that is Mandatory now can
// always stay so, also after an admin lowers the limit. changePreference has locked the
// candidate, so two new preferences can't both take the last place.
func checkMandatoryLimit(ctx context.Context, tx pgx.Tx, candidateID pgtype.UUID, name string) error {
	limit, err := settings.MaxMandatoryPreferences(ctx, tx)
	if err != nil {
		return err
	}
	saved, err := db.New(tx).ListPreferences(ctx, candidateID)
	if err != nil {
		return err
	}
	count := 0
	for _, preference := range saved {
		if preference.Level != "mandatory" {
			continue
		}
		if preference.Field == name {
			return nil
		}
		count++
	}
	if count >= limit {
		return conflict(fmt.Sprintf("You already have %d Mandatory preferences. Please change one to Preferred first.", limit))
	}
	return nil
}

// wholeNumber turns one side of a range into what the database saves: NULL when
// it is empty.
func wholeNumber(side *float64) pgtype.Int4 {
	if side == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*side), Valid: true}
}

// DeletePreference answers DELETE /api/v1/profile/preferences/{field}.
func DeletePreference(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		name := r.PathValue("field")
		if _, known := preferenceFields[name]; !known {
			httpx.WriteError(w, http.StatusNotFound, "Not found.")
			return
		}
		changePreference(w, r, notifier, accountID, name, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			return db.New(tx).DeletePreferences(ctx, db.DeletePreferencesParams{CandidateID: candidate.ID, Fields: []string{name}})
		})
	}
}

// removeUnanswered removes the preferences that compare an answer which the
// candidate has just emptied. answers holds the new answer for each of these fields.
func removeUnanswered(ctx context.Context, tx pgx.Tx, candidateID pgtype.UUID, answers map[string]pgtype.Text) error {
	var fields []string
	for field, answer := range answers {
		if !answer.Valid {
			fields = append(fields, field)
		}
	}
	return db.New(tx).DeletePreferences(ctx, db.DeletePreferencesParams{CandidateID: candidateID, Fields: fields})
}

// valuesProblem is the message for an accepted value that can't be used.
var valuesProblem = wrongAnswer{"values", "Please choose from the options."}

// checkPreference says what is wrong with a preference, or returns nil. It can't
// see the lists of options or the candidate's own answers: those are in the database.
func checkPreference(name, gender string, input preferenceInput) error {
	field := preferenceFields[name]
	if input.Level != "mandatory" && input.Level != "preferred" {
		return wrongAnswer{"level", optionProblem}
	}
	if field.onlyPreferred && input.Level == "mandatory" {
		return wrongAnswer{"level", "This can only be Preferred."}
	}
	if field.ownAnswer != nil { // only the level is used
		return nil
	}
	if field.highest > 0 {
		return checkRange(input.Min, input.Max, field.lowest, field.highest)
	}

	if len(input.Values) == 0 || len(input.Values) > 50 {
		return valuesProblem
	}
	// Someone looks for a partner of the other gender, so only a man can prefer a
	// hijab, and only a woman a beard.
	if (name == "hijab" && gender != "male") || (name == "beard" && gender != "female") {
		return valuesProblem
	}
	for _, value := range input.Values {
		if field.countries && !countries[value] {
			return valuesProblem
		}
		// "Prefer not to say" is an answer about yourself, never a wish (DEC-070).
		if field.values != nil && (value == "prefer_not_to_say" || !slices.Contains(field.values, value)) {
			return valuesProblem
		}
	}
	return nil
}

// checkRange checks a range of whole numbers. One side may be empty, not both.
func checkRange(low, high *float64, lowest, highest float64) error {
	wrong := wrongAnswer{"min", "Please enter a valid range."}
	if low == nil && high == nil {
		return wrong
	}
	for _, side := range []*float64{low, high} {
		if side != nil && (*side < lowest || *side > highest || *side != math.Trunc(*side)) {
			return wrong
		}
	}
	if low != nil && high != nil && *low > *high {
		return wrong
	}
	return nil
}

// preferredOptions checks that each option is in the list of this field, and
// returns their IDs, each one once. A hidden option is only accepted if it is
// already in the candidate's preference.
func preferredOptions(ctx context.Context, conn db.DBTX, candidateID pgtype.UUID, name string, values []string) ([]string, error) {
	saved, err := db.New(conn).ListPreferences(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	var current []pgtype.UUID
	for _, preference := range saved {
		if preference.Field != name {
			continue
		}
		for _, value := range preference.AcceptedValues {
			var id pgtype.UUID
			if err := id.Scan(value); err != nil {
				return nil, err
			}
			current = append(current, id)
		}
	}
	return optionIDs(ctx, conn, preferenceFields[name].list, values, current...)
}

// optionIDs checks that each option is in this list, and returns their IDs, each one once.
// A hidden option is only accepted if it is one of the current ones.
func optionIDs(ctx context.Context, conn db.DBTX, list string, values []string, current ...pgtype.UUID) ([]string, error) {
	var ids []string
	for _, value := range values {
		id, _, err := findOption(ctx, conn, list, value, valuesProblem, current...)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, id.String()) { // String always writes an ID in the same way
			ids = append(ids, id.String())
		}
	}
	return ids, nil
}

// CheckFilter checks a search filter, which is like a preference without a level, and
// returns its values as the database saves them. gender is the searcher's own. position is
// the place of the filter in the list, for the error message.
func CheckFilter(
	ctx context.Context, conn db.DBTX, gender string, position int, name string, values []string, low, high *float64,
) ([]string, error) {
	err := checkPreference(name, gender, preferenceInput{Level: "preferred", Values: values, Min: low, Max: high})
	if list := preferenceFields[name].list; err == nil && list != "" {
		values, err = optionIDs(ctx, conn, list, values)
	}
	var wrong wrongAnswer
	if errors.As(err, &wrong) {
		return nil, wrongAnswer{fmt.Sprintf("filters[%d].%s", position, wrong.field), wrong.message}
	}
	return values, err
}
