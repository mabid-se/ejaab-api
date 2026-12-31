package matching

import (
	"encoding/json"
	"slices"
	"testing"
)

// invited adds a pending invitation.
func (a *app) invited(t *testing.T, sender, recipient string) {
	t.Helper()
	a.exec(t, `INSERT INTO invitations (sender_id, recipient_id, account_id)
		SELECT one.id, other.id, one.account_id FROM candidates AS one, candidates AS other
		WHERE one.first_name = $1 AND other.first_name = $2`, sender, recipient)
}

// M5-01, AC-10
func TestCardsAndProfilesSayWhatThereIsBetweenTwoPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	bilal := a.candidate(t, "Bilal", "male")
	expectRelation := func(token, name, want string) {
		t.Helper()
		res := a.search(token, `{}`)
		var list struct{ Data []map[string]any }
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		// Search still shows invited people.
		i := slices.IndexFunc(list.Data, func(one map[string]any) bool { return one["firstName"] == name })
		if i < 0 || list.Data[i]["relation"] != want {
			t.Errorf("expected a card of %s with relation %s, got %s", name, want, res.Body)
		}
		if got := a.open(t, token, name)["relation"]; got != want {
			t.Errorf("profile of %s: expected relation %s, got %v", name, want, got)
		}
	}
	expectRelation(ali, "Hafsa", "none")
	a.invited(t, "Ali", "Hafsa")
	expectRelation(ali, "Hafsa", "invited")
	expectRelation(hafsa, "Ali", "invitation_received")
	expectRelation(ali, "Sara", "none")
	expectRelation(bilal, "Hafsa", "none")
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")
	expectRelation(ali, "Hafsa", "none")
	expectRelation(hafsa, "Ali", "none")
}

// M5-01, AC-10
func TestAPendingInvitationLeavesTheRecommendationsAndCloseMatches(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.expectRecommended(t, ali, "Sara", "Hafsa")
	a.expectRecommended(t, hafsa, "Ali")

	a.invited(t, "Ali", "Hafsa")
	a.expectRecommended(t, ali, "Sara")
	a.expectRecommended(t, hafsa) // in both directions
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")
	a.expectRecommended(t, ali, "Sara", "Hafsa")

	// Both women now miss one of his Mandatory preferences.
	a.prefer(t, "Ali", "smoking", "mandatory", "never")
	a.expectClose(t, ali, "Sara", "Hafsa")
	a.invited(t, "Ali", "Hafsa")
	a.expectClose(t, ali, "Sara")

	// A new set doesn't choose her either.
	a.exec(t, "DELETE FROM recommendations")
	a.expectClose(t, ali, "Sara")
}
