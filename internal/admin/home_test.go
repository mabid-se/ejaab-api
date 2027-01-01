package admin

import (
	"net/http"
	"testing"
)

const homeURL = "/api/v1/admin/home"

func TestTheHomePageShowsHowMuchWorkWaits(t *testing.T) {
	t.Parallel()
	a, _, bilal := newReviewAPI(t)
	sana := "Bearer " + a.logIn(t, "sana@example.com")
	expectJSON(t, a.call("GET", homeURL, sana), http.StatusOK, `{"chatImages":0,"editReviews":0,"identityChecks":0,"profileReviews":0}`)

	// Hafsa's and Ayesha's identities are verified, so only their profiles wait. Maryam's
	// profile is not in the queue yet, because her identity still waits.
	for _, name := range []string{"Hafsa", "Ayesha"} {
		check, _ := a.submitProfile(t, name)
		a.verify(t, check)
	}
	maryam, _ := a.submitProfile(t, "Maryam")
	a.submitCandidate(t, "Zainab")
	a.submitRepresentative(t, "Farhan", "")
	a.submitProfile(t, "Gone") // deleted people are in no queue
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE first_name = 'Gone'")
	expectJSON(t, a.call("GET", homeURL, sana), http.StatusOK, `{"chatImages":0,"editReviews":0,"identityChecks":3,"profileReviews":2}`)

	// A decision counts at once: Maryam's profile moves to the other queue.
	expectJSON(t, a.approve(maryam, bilal, goodApproval), http.StatusNoContent, "")
	expectJSON(t, a.call("GET", homeURL, sana), http.StatusOK, `{"chatImages":0,"editReviews":0,"identityChecks":2,"profileReviews":3}`)
	a.notices.Expect(t, "maryam"+reviewNews)
}

func TestTheHomePageHasTheSameNumbersAsTheQueues(t *testing.T) {
	t.Parallel()
	a, omar, bilal := newReviewAPI(t)
	sana := "Bearer " + a.logIn(t, "sana@example.com")
	mainPhoto := a.askMainPhoto(t, "Hafsa") // an edit of a live profile
	check, _ := a.submitProfile(t, "Ayesha")
	a.verify(t, check)
	a.submitProfile(t, "Maryam")
	a.submitCandidate(t, "Zainab")

	expectJSON(t, a.call("GET", homeURL, sana), http.StatusOK, `{"chatImages":0,"editReviews":1,"identityChecks":2,"profileReviews":1}`)
	if got := a.readQueue(t, bilal, ""); len(got.Data) != 2 || got.Meta.Total != 2 {
		t.Errorf("expected 2 identity checks, got %+v", got)
	}
	if got := a.readReviews(t, omar, ""); len(got.Data) != 2 || got.Meta.Total != 2 {
		t.Errorf("expected 1 profile and 1 edit, got %+v", got)
	}

	expectJSON(t, a.rejectProfile(mainPhoto, omar, `{"reasons":["photo_not_you"]}`), http.StatusNoContent, "")
	expectJSON(t, a.call("GET", homeURL, sana), http.StatusOK, `{"chatImages":0,"editReviews":0,"identityChecks":2,"profileReviews":1}`)
	a.notices.Expect(t, "hafsa"+reviewNews)
}

func TestEachRoleSeesOnlyTheNumbersOfItsOwnQueues(t *testing.T) {
	t.Parallel()
	a, _, _ := newReviewAPI(t)
	a.askMainPhoto(t, "Hafsa")
	check, _ := a.submitProfile(t, "Ayesha")
	a.verify(t, check)
	a.submitCandidate(t, "Zainab")
	const (
		everything = `{"chatImages":0,"editReviews":1,"identityChecks":1,"profileReviews":1}`
		identities = `{"chatImages":null,"editReviews":null,"identityChecks":1,"profileReviews":null}`
		profiles   = `{"chatImages":0,"editReviews":1,"identityChecks":null,"profileReviews":1}`
		nothing    = `{"chatImages":null,"editReviews":null,"identityChecks":null,"profileReviews":null}`
	)
	for role, want := range map[string]string{
		"super_admin": everything, "admin": everything, "senior_moderator": profiles,
		"moderator": profiles, "verification_officer": identities, "support": nothing,
	} {
		a.exec(t, "INSERT INTO admin_users (email, role) VALUES ($1 || '@example.com', $1)", role)
		t.Run(role, func(t *testing.T) {
			expectJSON(t, a.call("GET", homeURL, "Bearer "+a.logIn(t, role+"@example.com")), http.StatusOK, want)
		})
	}
}

func TestOnlyALoggedInAdminSeesTheHomePage(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	user := a.logInUser(t, "ali@example.com")
	for _, authorization := range []string{"", "Bearer wrong", user, "Bearer " + user} {
		expectError(t, a.call("GET", homeURL, authorization), http.StatusUnauthorized, "", logInAgain)
	}
}

func TestAFailedCountIsReported(t *testing.T) {
	t.Parallel()
	for _, table := range []string{"identity_checks", "profile_reviews", "chat_images"} {
		t.Run(table, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			sana := "Bearer " + a.logIn(t, "sana@example.com")
			a.exec(t, "ALTER TABLE "+table+" RENAME TO gone")
			expectError(t, a.call("GET", homeURL, sana), http.StatusInternalServerError, "", somethingWrong)
		})
	}
}

func TestTheHomePageCountsTheWaitingChatImages(t *testing.T) {
	t.Parallel()
	a, omar, image, _ := newImageAPI(t)
	expectJSON(t, a.call("GET", homeURL, omar), http.StatusOK, `{"chatImages":2,"editReviews":0,"identityChecks":null,"profileReviews":0}`)
	expectJSON(t, a.call("POST", imagesURL+"/"+image+"/reject", omar), http.StatusNoContent, "")
	expectJSON(t, a.call("GET", homeURL, omar), http.StatusOK, `{"chatImages":1,"editReviews":0,"identityChecks":null,"profileReviews":0}`)
}
