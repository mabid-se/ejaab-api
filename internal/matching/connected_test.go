package matching

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// connect connects two people, as after an accepted invitation.
func (a *app) connect(t *testing.T, sender, recipient string) {
	t.Helper()
	a.exec(t, `WITH accepted AS (
			INSERT INTO invitations (sender_id, recipient_id, account_id, status, answered_at)
			SELECT one.id, other.id, one.account_id, 'accepted', now() FROM candidates AS one, candidates AS other
			WHERE one.first_name = $1 AND other.first_name = $2 RETURNING id, sender_id, recipient_id)
		INSERT INTO connections (invitation_id, sender_id, recipient_id) SELECT id, sender_id, recipient_id FROM accepted`,
		sender, recipient)
}

// M5-04, AC-3
func TestAConnectedPersonSeesTheAnswersForAcceptedConnections(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, usman := a.candidate(t, "Ali", "male"), a.candidate(t, "Usman", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.answerEverything(t, "Hafsa")
	a.answerBeard(t, "Hafsa")
	a.connect(t, "Ali", "Hafsa")
	a.connect(t, "Hafsa", "Usman") // it doesn't matter who invited whom
	expect(t, a.send("PUT", selectedURL+"/"+a.id(t, "Usman"), hafsa, ""), http.StatusNoContent, "")
	for field := range answersOf {
		a.setLevel(t, "Hafsa", field, "verified_users")
	}
	everything := map[string]map[string]any{ali: a.open(t, ali, "Hafsa"), usman: a.open(t, usman, "Hafsa")}
	for field, answers := range answersOf {
		for level, sees := range map[string]struct{ ali, usman bool }{
			"accepted_connections": {true, true},
			"selected_users":       {false, true}, // she selected only Usman
			"only_me":              {false, false},
		} {
			a.setLevel(t, "Hafsa", field, level)
			for token, shown := range map[string]bool{ali: sees.ali, usman: sees.usman} {
				want := everything[token]
				if !shown {
					want = without(t, want, answers)
				}
				if got := a.open(t, token, "Hafsa"); !reflect.DeepEqual(got, want) {
					t.Errorf("%s for %s, selected %t: expected %v, got %v", field, level, token == usman, want, got)
				}
			}
		}
		a.setLevel(t, "Hafsa", field, "verified_users")
	}
}

// M5-04, AC-3
func TestTheSurnameAndClearPhotosAreForConnectedPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	a.exec(t, "UPDATE photos SET has_blurred_copy = true WHERE id = $1", mainPhoto)
	a.change(t, "Hafsa", "first_name_only = true, blur_until_accepted = true")
	expectSeen := func(token string, surname any, photos ...string) {
		t.Helper()
		if got := a.open(t, token, "Hafsa")["basics"].(map[string]any)["lastName"]; got != surname {
			t.Errorf("expected the surname %v, got %v", surname, got)
		}
		if got := a.shownPhotos(t, token, "Hafsa"); !slices.Equal(got, photos) {
			t.Errorf("expected the photos %q, got %q", photos, got)
		}
		card := a.find(t, token, `{}`).Data[0]
		if (card.Photo != nil) != (len(photos) > 0) || card.Photo != nil && card.Photo.Blurred != strings.Contains(photos[0], "blurred") {
			t.Errorf("expected a card with the first of %q, got %+v", photos, card.Photo)
		}
	}
	a.invited(t, "Ali", "Hafsa")
	expectSeen(ali, nil, "main blurred") // a pending invitation opens nothing
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")

	a.connect(t, "Ali", "Hafsa")
	expectSeen(ali, "Khan", "main", "second") // the second one has no blurred copy
	expectSeen(bilal, nil, "main blurred")
	for _, c := range []struct {
		album, main string
		photos      []string
	}{
		{"accepted_connections", "", []string{"main", "second"}},
		{"verified_users", "accepted_connections", []string{"main", "second"}},
		{"accepted_connections", "selected_users", []string{"second"}},
		{"selected_users", "", nil},
		{"only_me", "", nil},
	} {
		a.change(t, "Hafsa", "album_visibility = '"+c.album+"'")
		a.exec(t, "UPDATE photos SET visibility = nullif($2, '') WHERE id = $1", mainPhoto, c.main)
		expectSeen(ali, "Khan", c.photos...)
	}

	a.change(t, "Hafsa", "album_visibility = 'verified_users'")
	a.exec(t, "UPDATE connections SET ended_at = now()")
	expectSeen(ali, nil, "main blurred")
}

// M5-04, AC-8
func TestAProfileSaysWhichKindOfPersonElseReadsTheChats(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	expectReaders := func(want string) {
		t.Helper()
		if got, err := json.Marshal(a.open(t, ali, "Hafsa")["chatReaders"]); err != nil || string(got) != want {
			t.Errorf("expected %s, got %s", want, got)
		}
	}
	a.represent(t, "Farhan", "Ali", "wali", "read_conversations") // his own don't count here
	expectReaders(`[]`)
	a.represent(t, "Nadia", "Hafsa", "assistant", "browse", "send_invitations")
	expectReaders(`[]`)
	a.represent(t, "Omar", "Hafsa", "assistant", "read_conversations")
	expectReaders(`["representative"]`)
	a.represent(t, "Tariq", "Hafsa", "full_manager", "send_messages", "read_conversations")
	expectReaders(`["representative"]`) // each kind once
	a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	expectReaders(`["wali","representative"]`)
	a.exec(t, "UPDATE representative_links SET status = 'waiting' WHERE role <> 'wali'")
	expectReaders(`["wali"]`)
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	expectReaders(`[]`)
}

// M5-04, AC-9
func TestConnectedPeopleAreNotRecommendedToEachOther(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.expectRecommended(t, ali, "Sara", "Hafsa")
	a.connect(t, "Hafsa", "Ali")
	for token, name := range map[string]string{ali: "Hafsa", hafsa: "Ali"} {
		if profile := a.open(t, token, name); profile["relation"] != "connected" || profile["canInvite"] != false {
			t.Errorf("expected connected and no invitation, got %v %v", profile["relation"], profile["canInvite"])
		}
	}
	a.expectRecommended(t, ali, "Sara")
	a.expectRecommended(t, hafsa)
	a.exec(t, "DELETE FROM recommendations") // a new set doesn't choose them either
	a.expectRecommended(t, ali, "Sara")
	a.prefer(t, "Ali", "smoking", "mandatory", "never") // now both women are close matches
	a.expectClose(t, ali, "Sara")
}
