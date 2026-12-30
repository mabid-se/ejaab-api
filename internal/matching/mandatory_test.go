package matching

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

func mandatory(preference db.Preference) db.Preference {
	preference.Level = "mandatory"
	return preference
}

func TestBothMustPassTheMandatoryPreferencesOfTheOther(t *testing.T) {
	person := func(c db.Candidate, preferences ...db.Preference) matchable {
		return matchable{Candidate: c, preferences: preferences}
	}
	movesNot := func(country string, city pgtype.UUID) db.Candidate {
		return db.Candidate{Country: answer(country), CityID: city, Relocation: answer("partner_must_relocate")}
	}
	neverSmokes := db.Candidate{Smoking: answer("never")}
	smokes := db.Candidate{Smoking: answer("regularly")}
	noSmoker := prefers("smoking", "never")
	aged25To30 := between("age", number(25), number(30))
	familyInput := db.Candidate{FamilyRole: answer("family_input")}
	independent := db.Candidate{FamilyRole: answer("independent")}

	tests := []struct {
		name       string
		ali, hafsa matchable
		hisMissed  []string // his preferences that she fails
		herMissed  []string // her preferences that he fails
	}{
		{
			name:  "both pass",
			ali:   person(db.Candidate{Smoking: answer("never"), DateOfBirth: bornOn(1998, 1, 1)}, mandatory(noSmoker)),
			hafsa: person(neverSmokes, mandatory(aged25To30)),
		},
		{
			name:      "only she fails",
			ali:       person(neverSmokes, mandatory(noSmoker)),
			hafsa:     person(smokes, mandatory(noSmoker)),
			hisMissed: []string{"smoking"},
		},
		{
			name:      "both fail, on different fields",
			ali:       person(db.Candidate{DateOfBirth: bornOn(1981, 1, 1)}, mandatory(noSmoker)),
			hafsa:     person(smokes, mandatory(aged25To30)),
			hisMissed: []string{"smoking"},
			herMissed: []string{"age"},
		},
		{
			name: "she fails two of three",
			ali: person(db.Candidate{}, mandatory(noSmoker), mandatory(prefers("sect", "sunni")),
				mandatory(prefers("maritalStatus", "never_married"))),
			hafsa: person(db.Candidate{Smoking: answer("regularly"), Sect: answer("sunni"), MaritalStatus: answer("widowed")}),
			// in the order of his preferences
			hisMissed: []string{"smoking", "maritalStatus"},
		},
		{
			name:  "worth discussing passes",
			ali:   person(familyInput, mandatory(prefers("familyRole"))),
			hafsa: person(independent, mandatory(prefers("familyRole"))),
		},
		{
			name:      "she did not answer",
			ali:       person(neverSmokes, mandatory(noSmoker)),
			hafsa:     person(db.Candidate{}),
			hisMissed: []string{"smoking"},
		},
		{
			name:      "neither moves, different cities",
			ali:       person(movesNot("PK", lahore), mandatory(prefers("relocation"))),
			hafsa:     person(movesNot("PK", karachi), prefers("relocation")),
			hisMissed: []string{"relocation"},
		},
		{
			name:      "neither moves, different countries",
			ali:       person(movesNot("GB", london), mandatory(prefers("relocation"))),
			hafsa:     person(movesNot("PK", lahore), prefers("relocation")),
			hisMissed: []string{"relocation"},
		},
		{
			name:      "divorce in progress is not divorced",
			ali:       person(db.Candidate{}, mandatory(prefers("maritalStatus", "never_married", "divorced"))),
			hafsa:     person(db.Candidate{MaritalStatus: answer("divorce_in_progress")}),
			hisMissed: []string{"maritalStatus"},
		},
		{
			name:      "he is 45 and she wants 25 to 30",
			ali:       person(db.Candidate{DateOfBirth: bornOn(1981, 1, 1)}),
			hafsa:     person(db.Candidate{}, mandatory(aged25To30)),
			herMissed: []string{"age"},
		},
		{
			name:  "a Preferred conflict never fails",
			ali:   person(smokes, noSmoker),
			hafsa: person(smokes, noSmoker),
		},
		{
			name:  "no preferences",
			ali:   person(smokes),
			hafsa: person(neverSmokes),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := func(got mandatoryMisses, first, second []string) {
				t.Helper()
				if !slices.Equal(got.first, first) || !slices.Equal(got.second, second) {
					t.Errorf("got %+v, want first %v, second %v", got, first, second)
				}
				if want := len(first)+len(second) == 0; got.pass() != want {
					t.Errorf("pass: got %v, want %v", got.pass(), want)
				}
			}
			check(checkMandatory(tt.ali, tt.hafsa, matchDay), tt.hisMissed, tt.herMissed)
			check(checkMandatory(tt.hafsa, tt.ali, matchDay), tt.herMissed, tt.hisMissed)
		})
	}
}
