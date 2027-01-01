package matching

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const phoneNumber = "+923001234567"

// addPhone gives a candidate a number that was not verified with WhatsApp.
func (a *app) addPhone(t *testing.T, name, visibility string) {
	t.Helper()
	a.change(t, name, "phone_number = '"+phoneNumber+"', phone_visibility = '"+visibility+"'")
}

// expectPhone checks whether someone sees the unverified number of addPhone.
func (a *app) expectPhone(t *testing.T, why, token, name string, sees bool) {
	t.Helper()
	var want any // nil, which is null in the JSON
	if sees {
		want = map[string]any{"number": phoneNumber, "verified": false}
	}
	// The key must be there, also when it is null.
	if got, exists := a.open(t, token, name)["phone"]; !exists || !reflect.DeepEqual(got, want) {
		t.Errorf("%s: expected phone %v, got %v (in the answer: %t)", why, want, got, exists)
	}
}

// M5-12, AC-1, AC-2, AC-6 and AC-7
func TestAPrivateNumberIsOnlyForConnectedPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, usman := a.candidate(t, "Ali", "male"), a.candidate(t, "Usman", "male")
	a.candidate(t, "Fatima", "female")
	a.addPhone(t, "Fatima", "private")
	a.expectPhone(t, "nothing between them", ali, "Fatima", false)
	a.invited(t, "Fatima", "Ali")
	a.invited(t, "Usman", "Fatima")
	a.expectPhone(t, "she invited him", ali, "Fatima", false)
	a.expectPhone(t, "he invited her", usman, "Fatima", false)
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")

	a.connect(t, "Fatima", "Ali")
	a.expectPhone(t, "connected, she invited", ali, "Fatima", true)
	a.expectPhone(t, "someone else is connected", usman, "Fatima", false)
	a.connect(t, "Usman", "Fatima")
	a.expectPhone(t, "connected, he invited", usman, "Fatima", true)

	a.change(t, "Fatima", "phone_verified_at = now()")
	if got := a.open(t, ali, "Fatima")["phone"]; !reflect.DeepEqual(got, map[string]any{"number": phoneNumber, "verified": true}) {
		t.Errorf("expected a verified number, got %v", got)
	}
	a.exec(t, "UPDATE connections SET ended_at = now()")
	a.expectPhone(t, "the connection ended", ali, "Fatima", false)
}

// M5-12, AC-3, AC-4 and AC-9
func TestAnOpenNumberIsForVerifiedUsersWhoMayInvite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, usman := a.candidate(t, "Ali", "male"), a.candidate(t, "Usman", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhone(t, "Hafsa", "open")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")

	a.change(t, "Ali", "verification_status = 'pending'")
	for _, token := range []string{ali, farhan} {
		res := a.send("GET", profileURL(a.id(t, "Hafsa")), token, "")
		if res.Code != http.StatusForbidden || strings.Contains(res.Body.String(), phoneNumber) {
			t.Errorf("expected no profile before the verification, got %d %s", res.Code, res.Body)
		}
	}
	a.change(t, "Ali", "verification_status = 'verified'")
	a.expectPhone(t, "no Mandatory preference", ali, "Hafsa", true)

	a.prefer(t, "Hafsa", "smoking", "mandatory", "never")
	a.change(t, "Ali", "smoking = 'regularly'")
	a.change(t, "Usman", "smoking = 'never'")
	a.expectPhone(t, "he fails her Mandatory preference", ali, "Hafsa", false)
	a.expectPhone(t, "his representative", farhan, "Hafsa", false)
	a.expectPhone(t, "he passes", usman, "Hafsa", true)

	// A connection is enough, even when he fails her preference.
	a.connect(t, "Ali", "Hafsa")
	a.expectPhone(t, "connected", ali, "Hafsa", true)
	a.exec(t, "UPDATE connections SET ended_at = now()")
	a.expectPhone(t, "not connected any more", ali, "Hafsa", false)

	a.change(t, "Hafsa", "who_can_invite = 'anyone_verified'")
	a.expectPhone(t, "anyone verified may invite her", ali, "Hafsa", true)
	a.expectPhone(t, "his representative", farhan, "Hafsa", true)
}

// M5-12: only her setting and preferences count, not the other reasons to refuse an invitation.
func TestOtherReasonsNotToInviteDontHideAnOpenNumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhone(t, "Hafsa", "open")
	a.prefer(t, "Hafsa", "smoking", "mandatory", "never")
	a.change(t, "Ali", "smoking = 'never'")
	expectOnlyPhone := func(why string) {
		t.Helper()
		a.expectPhone(t, why, ali, "Hafsa", true)
		if a.open(t, ali, "Hafsa")["canInvite"] != false {
			t.Errorf("%s: expected that he can't invite her", why)
		}
	}
	a.invited(t, "Ali", "Hafsa")
	expectOnlyPhone("a pending invitation")
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")
	a.invited(t, "Ali", "Hafsa")
	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")
	expectOnlyPhone("invited twice already")
	a.change(t, "Ali", "profile_visibility = 'hidden'")
	expectOnlyPhone("his own profile is hidden")
	a.change(t, "Ali", "profile_visibility = 'discoverable', approval_status = 'pending'")
	expectOnlyPhone("his own profile is not approved")
	a.change(t, "Ali", "smoking = 'regularly'")
	a.expectPhone(t, "not approved, and he fails her preference", ali, "Hafsa", false)
}

// M5-12: inviting and seeing the number never disagree, also about answers that are hidden
// or missing.
func TestAnOpenNumberFollowsTheInvitationRule(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhone(t, "Hafsa", "open")
	expectBoth := func(why string, want bool) {
		t.Helper()
		a.expectPhone(t, why, ali, "Hafsa", want)
		if got := a.open(t, ali, "Hafsa")["canInvite"]; got != want {
			t.Errorf("%s: expected canInvite %t, got %v", why, want, got)
		}
	}
	// This preference compares his answer with her own, which she hides.
	a.prefer(t, "Hafsa", "futureChildren", "mandatory")
	a.change(t, "Hafsa", "future_children = 'want'")
	a.setLevel(t, "Hafsa", "futureChildren", "only_me")
	a.change(t, "Ali", "future_children = 'want'")
	a.setLevel(t, "Ali", "futureChildren", "only_me")
	expectBoth("both hide the same answer", true)
	a.change(t, "Ali", "future_children = 'dont_want'")
	expectBoth("both hide a different answer", false)
	a.exec(t, "DELETE FROM preferences")

	// The city is in the option lists.
	a.prefer(t, "Hafsa", "city", "mandatory", a.option(t, "city", "Lahore"))
	expectBoth("he lives in her city", true)
	a.change(t, "Ali", "city_id = $1::uuid", a.option(t, "city", "Karachi"))
	expectBoth("he lives in another city", false)
	a.exec(t, "DELETE FROM preferences")

	a.prefer(t, "Hafsa", "country", "mandatory", "PK")
	expectBoth("he lives in her country", true)
	a.change(t, "Ali", "country = NULL, city_id = NULL") // only the country of his account is known
	expectBoth("he did not say where he lives", false)
}

// M5-12, AC-5
func TestANumberThatIsNotShownLooksLikeNoNumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.prefer(t, "Hafsa", "smoking", "mandatory", "never") // he did not answer that
	url := profileURL(a.id(t, "Hafsa"))
	without := strings.TrimSpace(a.send("GET", url, ali, "").Body.String())
	if !strings.Contains(without, `"phone":null`) {
		t.Errorf("expected phone null without a number, got %s", without)
	}
	for _, visibility := range []string{"private", "open"} {
		a.addPhone(t, "Hafsa", visibility)
		a.change(t, "Hafsa", "phone_verified_at = now()")
		expect(t, a.send("GET", url, ali, ""), http.StatusOK, without)
	}
}

// M5-12, AC-8
func TestACardNeverHasANumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhone(t, "Hafsa", "open")
	expectNone := func(method, url, body string) {
		t.Helper()
		got := a.send(method, url, ali, body).Body.String()
		if !strings.Contains(got, "Hafsa") || strings.Contains(got, "phone") || strings.Contains(got, phoneNumber) {
			t.Errorf("%s: expected her card without a number, got %s", url, got)
		}
	}
	expect(t, a.send("PUT", profileURL(a.id(t, "Hafsa"))+"/shortlist", ali, ""), http.StatusNoContent, "")
	expect(t, a.send("PUT", selectedURL+"/"+a.id(t, "Hafsa"), ali, ""), http.StatusNoContent, "")
	expectNone("POST", searchURL, `{}`)
	expectNone("GET", recommendationsURL, "")
	expectNone("GET", shortlistURL, "")
	expectNone("GET", selectedURL, "")
	a.prefer(t, "Ali", "smoking", "mandatory", "never") // now she is a close match
	expectNone("GET", closeMatchesURL, "")
	expect(t, a.send("PUT", profileURL(a.id(t, "Hafsa"))+"/not-interested", ali, ""), http.StatusNoContent, "")
	expectNone("GET", notInterestedURL, "")
}
