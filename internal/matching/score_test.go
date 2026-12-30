package matching

import (
	"testing"

	"github.com/mabid-se/ejaab-api/internal/db"
)

func TestTheScoreIsTheShareOfPreferredItemsThatMatch(t *testing.T) {
	person := func(c db.Candidate, preferences ...db.Preference) matchable {
		return matchable{Candidate: c, preferences: preferences}
	}
	// Hafsa matches the sect, is worth discussing on the family role and the timeline,
	// and is a conflict on smoking and practice.
	ali := person(
		db.Candidate{FamilyRole: answer("family_input"), MarriageTimeline: answer("within_6_months")},
		prefers("sect", "sunni"), prefers("familyRole"), prefers("marriageTimeline"),
		prefers("smoking", "never"), prefers("practice", "practising"),
	)
	hafsa := person(db.Candidate{
		Sect: answer("sunni"), FamilyRole: answer("independent"), MarriageTimeline: answer("6_to_12_months"),
		Smoking: answer("regularly"), Practice: answer("moderate"),
	}, prefers("familyRole"))
	sunni := db.Candidate{Sect: answer("sunni")}

	tests := []struct {
		name          string
		viewer, other matchable
		// The highest whole minimum that the other person still reaches.
		highest int
	}{
		{"one of five matches and two are worth discussing", ali, hafsa, 40},
		{"she has her own score for him", hafsa, ali, 50},
		{"all match", person(db.Candidate{}, prefers("sect", "sunni")), person(sunni), 100},
		{"a conflict counts as 0", person(db.Candidate{}, prefers("sect", "shia")), person(sunni), 0},
		{"no answer counts as 0", person(db.Candidate{}, prefers("sect", "sunni"), prefers("smoking", "never")), person(sunni), 50},
		{
			"two of three is 66.67, which is not enough for 67",
			person(db.Candidate{}, prefers("sect", "sunni"), prefers("country", "PK"), prefers("smoking", "never")),
			person(db.Candidate{Sect: answer("sunni"), Country: answer("PK")}),
			66,
		},
		{
			"a Mandatory match does not raise it",
			person(db.Candidate{}, mandatory(prefers("sect", "sunni")), prefers("smoking", "never")), person(sunni), 0,
		},
		{
			"a Mandatory conflict does not lower it",
			person(db.Candidate{}, prefers("sect", "sunni"), mandatory(prefers("smoking", "never"))), person(sunni), 100,
		},
		{"no preferences", person(db.Candidate{}), hafsa, 100},
		{"only Mandatory preferences", person(db.Candidate{}, mandatory(prefers("smoking", "never"))), hafsa, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scoreFor(tt.viewer, tt.other, matchDay)
			for minimum := range 101 {
				if want := minimum <= tt.highest; got.reaches(minimum) != want {
					t.Errorf("minimum %d: got %v, want %v", minimum, !want, want)
				}
			}
		})
	}
}
