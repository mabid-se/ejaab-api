package profiles

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

const morePrivateAlbum = "A photo can't be more open than your album."

// setAlbum chooses who sees the album.
func (a *app) setAlbum(t *testing.T, token, level string) {
	t.Helper()
	expect(t, a.send("PUT", photoPrivacyURL, token, `{"albumVisibility":"`+level+`","blurUntilAccepted":false}`),
		http.StatusNoContent, "")
}

func visibilityURL(photoID string) string { return photosURL + "/" + photoID + "/visibility" }

// expectLevels checks who sees each photo, in the order of the photos.
func (a *app) expectLevels(t *testing.T, token string, want ...string) {
	t.Helper()
	var got []string
	for _, one := range a.photos(t, token) {
		got = append(got, one.Visibility)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("expected the levels %v, got %v", want, got)
	}
}

func TestTheStricterOfTheAlbumAndThePhotoCounts(t *testing.T) {
	t.Parallel()
	const verified, accepted, onlyMe, none = "verified_users", "accepted_connections", "only_me", ""
	const selected = "selected_users" // between accepted and onlyMe
	for _, c := range []struct{ album, own, want string }{
		{verified, none, verified}, {verified, verified, verified}, {verified, accepted, accepted}, {verified, onlyMe, onlyMe},
		{accepted, none, accepted}, {accepted, verified, accepted}, {accepted, accepted, accepted}, {accepted, onlyMe, onlyMe},
		{onlyMe, none, onlyMe}, {onlyMe, verified, onlyMe}, {onlyMe, accepted, onlyMe}, {onlyMe, onlyMe, onlyMe},
		{verified, selected, selected}, {accepted, selected, selected}, {onlyMe, selected, onlyMe},
		{selected, none, selected}, {selected, verified, selected}, {selected, accepted, selected}, {selected, selected, selected},
		{selected, onlyMe, onlyMe},
	} {
		if got := photoVisibility(c.album, pgtype.Text{String: c.own, Valid: c.own != none}); got != c.want {
			t.Errorf("album %s and photo %q: expected %s, got %s", c.album, c.own, c.want, got)
		}
	}
}

func TestAPhotoFollowsTheAlbumAtFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	if got := a.addPhoto(t, hafsa).Visibility; got != "verified_users" {
		t.Errorf("expected a new photo for verified_users, got %q", got)
	}
	a.expectLevels(t, hafsa, "verified_users")

	a.setAlbum(t, hafsa, "accepted_connections")
	if got := a.addPhoto(t, hafsa).Visibility; got != "accepted_connections" {
		t.Errorf("expected a new photo for accepted_connections, got %q", got)
	}
	a.expectLevels(t, hafsa, "accepted_connections", "accepted_connections")
}

func TestOnePhotoCanBeMorePrivateThanTheAlbum(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.addPhoto(t, hafsa)
	two := a.addPhoto(t, hafsa).ID

	expect(t, a.send("PUT", visibilityURL(two), hafsa, `{"visibility":"only_me"}`), http.StatusNoContent, "")
	a.expectLevels(t, hafsa, "verified_users", "only_me")

	expect(t, a.send("PUT", visibilityURL(two), hafsa, `{"visibility":null}`), http.StatusNoContent, "")
	a.expectLevels(t, hafsa, "verified_users", "verified_users") // it follows the album again
}

func TestAPhotoCantBeMoreOpenThanTheAlbum(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one := a.addPhoto(t, hafsa).ID
	a.setAlbum(t, hafsa, "accepted_connections")

	expectFieldError(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"verified_users"}`), "visibility", morePrivateAlbum)
	a.expectLevels(t, hafsa, "accepted_connections")
	expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"accepted_connections"}`), http.StatusNoContent, "")

	a.setAlbum(t, hafsa, "only_me")
	expectFieldError(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"accepted_connections"}`), "visibility", morePrivateAlbum)
	a.expectLevels(t, hafsa, "only_me")
}

func TestAPhotoInAnAlbumForSelectedUsersCantBeForAcceptedConnections(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one := a.addPhoto(t, hafsa).ID

	expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"selected_users"}`), http.StatusNoContent, "")
	a.expectLevels(t, hafsa, "selected_users") // stricter than the open album
	a.setAlbum(t, hafsa, "selected_users")
	for _, level := range []string{"verified_users", "accepted_connections"} {
		expectFieldError(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"`+level+`"}`), "visibility", morePrivateAlbum)
	}
	for _, level := range []string{"selected_users", "only_me"} {
		expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"`+level+`"}`), http.StatusNoContent, "")
		a.expectLevels(t, hafsa, level)
	}
}

func TestAPhotoNeverBecomesMoreOpenThanTheCandidateLastChose(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one := a.addPhoto(t, hafsa).ID
	a.addPhoto(t, hafsa)
	expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"accepted_connections"}`), http.StatusNoContent, "")

	a.setAlbum(t, hafsa, "only_me")
	a.expectLevels(t, hafsa, "only_me", "only_me")

	a.setAlbum(t, hafsa, "verified_users")
	a.expectLevels(t, hafsa, "accepted_connections", "verified_users")
}

func TestThePhotoLevelMustBeOneOfTheOptions(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one := a.addPhoto(t, hafsa).ID
	expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"only_me"}`), http.StatusNoContent, "")

	// Without an answer the photo must not follow the album: that could open it.
	for _, body := range []string{
		`{"visibility":"public"}`, `{"visibility":"Only_Me"}`, `{"visibility":""}`, `{}`,
	} {
		expectFieldError(t, a.send("PUT", visibilityURL(one), hafsa, body), "visibility", chooseOption)
	}
	a.expectLevels(t, hafsa, "only_me")
}

func TestNobodyChangesThePhotoOfSomeoneElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	hers, removed := a.addPhoto(t, hafsa).ID, a.addPhoto(t, ali).ID
	expect(t, a.send("DELETE", photosURL+"/"+removed, ali, ""), http.StatusNoContent, "")

	for _, id := range []string{hers, removed, "22222222-2222-4222-8222-222222222222", "not-an-ID"} {
		expect(t, a.send("PUT", visibilityURL(id), ali, `{"visibility":"only_me"}`), http.StatusNotFound, photoNotFound)
	}
	a.expectLevels(t, hafsa, "verified_users")
}

func TestAPhotoOpenedWhileTheAlbumIsTightenedNeverEndsUpMoreOpen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one := a.addPhoto(t, hafsa).ID

	for range 20 { // the requests must overlap, so one try could miss a mistake
		a.setAlbum(t, hafsa, "verified_users")
		expect(t, a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"only_me"}`), http.StatusNoContent, "")

		var opened int
		var group sync.WaitGroup
		group.Go(func() { a.setAlbum(t, hafsa, "accepted_connections") })
		group.Go(func() { opened = a.send("PUT", visibilityURL(one), hafsa, `{"visibility":"verified_users"}`).Code })
		group.Wait()

		switch opened {
		case http.StatusNoContent: // the photo was first, and now follows the stricter album
			a.expectLevels(t, hafsa, "accepted_connections")
		case http.StatusBadRequest: // the album was first, so the photo kept its level
			a.expectLevels(t, hafsa, "only_me")
		default:
			t.Fatalf("expected 204 or 400, got %d", opened)
		}
	}
}
