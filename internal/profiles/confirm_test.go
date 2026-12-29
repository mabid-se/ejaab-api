package profiles

import (
	"encoding/json"
	"net/http"
	"testing"
)

const (
	confirmIdentity  = `{"errors":[{"field":"confirmed","message":"Changing this requires identity verification again."}],"message":"Please confirm this change.","statusCode":409}`
	confirmMainPhoto = `{"errors":[{"field":"confirmed","message":"We check a new main photo first. Until then, your current one stays."}],"message":"Please confirm this change.","statusCode":409}`
)

// verified signs up Hafsa Khan from Lahore, who is verified and whose profile is live.
func (a *app) verified(t *testing.T) string {
	t.Helper()
	hafsa := a.candidate(t, "hafsa", "female")
	a.save(t, "PUT", basicsURL, hafsa, basics(a.city(t, "Lahore"), nil))
	a.exec(t, "DELETE FROM profile_history")
	a.exec(t, "UPDATE candidates SET verification_status = 'verified', approval_status = 'approved'")
	return hafsa
}

// expectNames checks the live name and city, and the name that waits.
func (a *app) expectNames(t *testing.T, want string) {
	t.Helper()
	if got := a.query(t, `SELECT concat_ws(' ', candidates.first_name, candidates.last_name, options.name, '/',
			changes.first_name, changes.last_name)
		FROM candidates JOIN options ON options.id = city_id
		LEFT JOIN identity_changes AS changes ON changes.candidate_id = candidates.id`); got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestAVerifiedNameChangesOnlyAfterAWarningAndThenWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.verified(t)
	karachi := a.city(t, "Karachi")

	// Without confirming, nothing is saved, also not the city.
	for _, confirmed := range []any{nil, false} {
		res := a.send("PUT", basicsURL, hafsa, basics(karachi, map[string]any{"lastName": "Malik", "confirmed": confirmed}))
		expect(t, res, http.StatusConflict, confirmIdentity)
	}
	expect(t, a.send("PUT", basicsURL, hafsa, basics(karachi, map[string]any{"firstName": "Hafza"})), http.StatusConflict, confirmIdentity)
	a.expectNames(t, "Hafsa Khan Lahore /")
	a.expectHistory(t, hafsa)

	// A wrong answer is told first.
	expectFieldError(t, a.send("PUT", basicsURL, hafsa, basics("", map[string]any{"lastName": "Malik"})),
		"cityId", "Please choose a city from the list.")

	a.save(t, "PUT", basicsURL, hafsa, basics(karachi, map[string]any{"lastName": "Malik", "confirmed": true}))
	a.expectNames(t, "Hafsa Khan Karachi / Hafsa Malik")
	a.expectHistory(t, hafsa, "Hafsa Khan profile_changed city lastName")
}

func TestAWaitingNameStaysUntilAnotherNewNameReplacesIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.verified(t)
	lahore, karachi := a.city(t, "Lahore"), a.city(t, "Karachi")
	a.save(t, "PUT", basicsURL, hafsa, basics(lahore, map[string]any{"lastName": "Malik", "confirmed": true}))

	// The form shows the live name, so sending it again doesn't touch the change.
	a.save(t, "PUT", basicsURL, hafsa, basics(karachi, nil))
	a.expectNames(t, "Hafsa Khan Karachi / Hafsa Malik")
	// The name that waits was already confirmed.
	a.save(t, "PUT", basicsURL, hafsa, basics(karachi, map[string]any{"lastName": "Malik"}))

	other := map[string]any{"lastName": nil}
	expect(t, a.send("PUT", basicsURL, hafsa, basics(karachi, other)), http.StatusConflict, confirmIdentity)
	other["confirmed"] = true
	a.save(t, "PUT", basicsURL, hafsa, basics(karachi, other))
	a.expectNames(t, "Hafsa Khan Karachi / Hafsa")
}

func TestThereIsNoWarningWithoutAReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.verified(t)
	karachi := a.city(t, "Karachi")

	a.save(t, "PUT", basicsURL, hafsa, basics(karachi, nil)) // only the city
	a.expectNames(t, "Hafsa Khan Karachi /")

	for _, status := range []string{"not_submitted", "resubmission_required"} { // never verified
		a.exec(t, "UPDATE candidates SET verification_status = $1, first_name = 'Someone'", status)
		a.save(t, "PUT", basicsURL, hafsa, basics(karachi, nil))
		a.expectNames(t, "Hafsa Khan Karachi /")
	}

	a.exec(t, "UPDATE candidates SET verification_status = 'expired'") // was verified
	expect(t, a.send("PUT", basicsURL, hafsa, basics(karachi, map[string]any{"lastName": "Malik"})), http.StatusConflict, confirmIdentity)
}

func TestAFullManagerConfirmsAChangedNameAndTheCandidateHearsIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan := a.aliWithFarhan(t)
	lahore := a.city(t, "Lahore")
	a.save(t, "PUT", basicsURL, ali, basics(lahore, nil))
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")

	a.save(t, "PUT", basicsURL, farhan, basics(lahore, map[string]any{"lastName": "Malik", "confirmed": true}))

	a.notices.Expect(t, aliIsTold)
	a.expectNames(t, "Hafsa Khan Lahore / Hafsa Malik")
}

// order writes a request that puts the photos in this order.
func order(confirmed bool, photoIDs ...string) string {
	text, _ := json.Marshal(map[string]any{"ids": photoIDs, "confirmed": confirmed})
	return string(text)
}

// expectWaiting checks which photo waits to be the main one, "" for none, for the app and
// for the moderators.
func (a *app) expectWaiting(t *testing.T, token, want string) {
	t.Helper()
	res := a.send("GET", photosURL, token, "")
	var list struct {
		Data []struct {
			ID            string
			WaitingAsMain *bool // nil when it is missing
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, photo := range list.Data {
		if photo.WaitingAsMain == nil || *photo.WaitingAsMain != (photo.ID == want) {
			t.Errorf("wrong waitingAsMain for %s, expected only %q to wait: %s", photo.ID, want, res.Body)
		}
	}
	if got := a.query(t, `SELECT coalesce(string_agg(photo_id::text, ' '), '') FROM profile_reviews
		WHERE kind = 'main_photo' AND status = 'pending'`); got != want {
		t.Errorf("expected the photo %q in the queue, got %q", want, got)
	}
}

func TestANewMainPhotoOfALiveProfileWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.verified(t)
	one, two, three := a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID
	a.expectWaiting(t, hafsa, "")

	expect(t, a.send("PUT", photosURL+"/order", hafsa, order(false, three, two, one)), http.StatusConflict, confirmMainPhoto)
	a.expectPhotos(t, hafsa, one, two, three)

	a.save(t, "PUT", photosURL+"/order", hafsa, order(true, three, two, one))
	a.expectPhotos(t, hafsa, one, three, two) // the main photo stays first, the rest moved
	a.expectWaiting(t, hafsa, three)

	// The others can move without a warning, and asking for the same one again is fine.
	a.save(t, "PUT", photosURL+"/order", hafsa, order(false, one, two, three))
	a.save(t, "PUT", photosURL+"/order", hafsa, order(false, three, one, two))
	a.expectPhotos(t, hafsa, one, three, two)
	a.expectWaiting(t, hafsa, three)

	// Another choice replaces the request.
	expect(t, a.send("PUT", photosURL+"/order", hafsa, order(false, two, one, three)), http.StatusConflict, confirmMainPhoto)
	a.expectWaiting(t, hafsa, three)
	a.save(t, "PUT", photosURL+"/order", hafsa, order(true, two, one, three))
	a.expectWaiting(t, hafsa, two)

	// Another photo can go, and removing the one that waits ends the request.
	a.save(t, "DELETE", photosURL+"/"+three, hafsa, "")
	a.expectWaiting(t, hafsa, two)
	a.save(t, "DELETE", photosURL+"/"+two, hafsa, "")
	a.expectWaiting(t, hafsa, "")
	a.expectPhotos(t, hafsa, one)
}

func TestAMainPhotoChangesAtOnceUntilTheProfileIsApproved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.verified(t)
	one, two := a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID
	for _, status := range []string{"draft", "pending", "rejected"} {
		a.exec(t, "UPDATE candidates SET approval_status = $1", status)
		a.save(t, "PUT", photosURL+"/order", hafsa, ids(two, one))
		a.expectPhotos(t, hafsa, two, one)
		a.expectWaiting(t, hafsa, "")
		one, two = two, one
	}
}
