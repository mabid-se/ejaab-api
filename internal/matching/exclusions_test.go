package matching

import "testing"

// event adds something that one candidate did about another, from the candidate's account.
func (a *app) event(t *testing.T, name, kind, other string) {
	t.Helper()
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT one.id, other.id, $2, one.account_id FROM candidates AS one, candidates AS other
		WHERE one.first_name = $1 AND other.first_name = $3`, name, kind, other)
}

// undo undoes what one candidate did about another.
func (a *app) undo(t *testing.T, name, kind, other string) {
	t.Helper()
	a.exec(t, `UPDATE relationship_events SET undone_at = now()
		WHERE candidate_id = (SELECT id FROM candidates WHERE first_name = $1) AND kind = $2
			AND other_candidate_id = (SELECT id FROM candidates WHERE first_name = $3)`, name, kind, other)
}

func TestWhoIsExcludedIsNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	// Two others, who must always be found.
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Sara", "female")

	for _, test := range []struct {
		name, kind, other          string
		aliFindsHafsa, sheFindsAli bool
	}{
		{"Ali", "blocked", "Hafsa", false, false},
		{"Hafsa", "blocked", "Ali", false, false},
		{"Hafsa", "hidden_from", "Ali", false, true},
		{"Ali", "hidden_from", "Hafsa", true, false},
		{"Hafsa", "rejected", "Ali", false, true},
		{"Ali", "rejected", "Hafsa", true, false},
		{"Hafsa", "connection_ended", "Ali", false, true},
		{"Ali", "connection_ended", "Hafsa", true, false},
		{"Ali", "not_interested", "Hafsa", false, true},
		{"Hafsa", "not_interested", "Ali", true, false},
	} {
		t.Log(test.name, test.kind, test.other) // shown only when the test fails
		a.event(t, test.name, test.kind, test.other)
		// expectFound checks the total too, so it doesn't show that anybody is missing.
		if test.aliFindsHafsa {
			a.expectFound(t, ali, `{}`, "Sara", "Hafsa")
		} else {
			a.expectFound(t, ali, `{}`, "Sara")
		}
		if test.sheFindsAli {
			a.expectFound(t, hafsa, `{}`, "Bilal", "Ali")
		} else {
			a.expectFound(t, hafsa, `{}`, "Bilal")
		}

		a.undo(t, test.name, test.kind, test.other)
		a.expectFound(t, ali, `{}`, "Sara", "Hafsa")
		a.expectFound(t, hafsa, `{}`, "Bilal", "Ali")
	}
}

func TestOnlyTheExclusionsThatAreNotUndoneCount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")

	a.event(t, "Ali", "blocked", "Hafsa")
	a.event(t, "Hafsa", "blocked", "Ali")
	a.event(t, "Hafsa", "rejected", "Ali")
	a.undo(t, "Ali", "blocked", "Hafsa")
	a.expectFound(t, ali, `{}`)
	a.expectFound(t, hafsa, `{}`) // her own block still counts
	a.undo(t, "Hafsa", "blocked", "Ali")
	a.expectFound(t, ali, `{}`) // the rejection still counts
	a.expectFound(t, hafsa, `{}`, "Ali")
	a.undo(t, "Hafsa", "rejected", "Ali")
	a.expectFound(t, ali, `{}`, "Hafsa")

	a.event(t, "Hafsa", "rejected", "Ali") // the same thing again, after it was undone
	a.expectFound(t, ali, `{}`)
}

func TestAHiddenProfileIsNotFoundButCanSearch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	for _, visibility := range []string{"hidden", "found_match"} {
		a.change(t, "Hafsa", "profile_visibility = '"+visibility+"'")
		a.expectFound(t, ali, `{}`)
		a.expectFound(t, hafsa, `{}`, "Ali")
	}
	a.change(t, "Hafsa", "profile_visibility = 'discoverable'")
	a.expectFound(t, ali, `{}`, "Hafsa")
}

func TestTheExclusionsOfTheCandidateCountForARepresentative(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.candidate(t, "Maryam", "female")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")
	a.expectFound(t, farhan, `{}`, "Maryam", "Sara", "Hafsa")

	a.event(t, "Ali", "not_interested", "Hafsa")
	a.event(t, "Sara", "blocked", "Ali")
	a.expectFound(t, farhan, `{}`, "Maryam")
}
