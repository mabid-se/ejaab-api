package profiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	historyURL = "/api/v1/profile/history"

	aliIsTold = "ali@example.com: There is an update to your profile."
)

// aliWithFarhan signs up Farhan with his draft, and Ali, who has joined it.
func (a *app) aliWithFarhan(t *testing.T) (ali, farhan string) {
	t.Helper()
	farhan = a.representative(t, "farhan")
	ali = a.signUp(t, "ali", "candidate")
	a.exec(t, "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'")
	return ali, farhan
}

// save makes a change that must succeed.
func (a *app) save(t *testing.T, method, url, token, body string) {
	t.Helper()
	if res := a.send(method, url, token, body); res.Code != http.StatusNoContent {
		t.Fatalf("%s %s: expected 204, got %d %s", method, url, res.Code, res.Body)
	}
}

// expectHistory checks the whole history, newest first. Each entry is written as
// "Farhan profile_changed jobTitle profession".
func (a *app) expectHistory(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", historyURL, token, "")
	var history struct {
		Data []struct {
			At     time.Time
			By     struct{ Name string }
			Action string
			Fields []string
		}
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &history); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and the history, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, entry := range history.Data {
		got = append(got, strings.TrimSpace(entry.By.Name+" "+entry.Action+" "+strings.Join(entry.Fields, " ")))
		if ago := time.Since(entry.At); ago < 0 || ago > time.Minute {
			t.Errorf("expected the moment of the change, got %s", entry.At)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("expected the history\n%s\ngot\n%s", strings.Join(want, "\n"), strings.Join(got, "\n"))
	}
	if history.Meta.Page != 1 || history.Meta.PageSize != 50 || history.Meta.Total != len(want) {
		t.Errorf("expected page 1 of %d entries, got %+v", len(want), history.Meta)
	}
}

func TestTheCandidateHearsAndSeesWhatARepresentativeChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan := a.aliWithFarhan(t)
	engineer := a.option(t, "profession", "Software engineer")

	a.save(t, "PUT", workURL, farhan, `{"professionId":"`+engineer+`"}`)

	a.notices.Expect(t, aliIsTold)
	a.expectHistory(t, ali, "Farhan profile_changed profession")
	a.expectHistory(t, farhan, "Farhan profile_changed profession")
	entry := a.send("GET", historyURL, ali, "").Body.String()
	if !strings.Contains(entry, `{"action":"profile_changed","at":"`) ||
		!strings.Contains(entry, `Z","by":{"isCandidate":false,"name":"Farhan"},"fields":["profession"]}`) {
		t.Errorf("not written as in the contract: %s", entry)
	}

	a.save(t, "PUT", textsURL, ali, `{"aboutMe":"I like books."}`)
	a.notices.Expect(t) // he did it himself
	a.expectHistory(t, farhan, "Ali profile_changed aboutMe", "Farhan profile_changed profession")
	if entry := a.send("GET", historyURL, farhan, "").Body.String(); !strings.Contains(entry, `"by":{"isCandidate":true,"name":"Ali"}`) {
		t.Errorf("expected Ali as the candidate, got %s", entry)
	}
}

func TestEveryChangeIsInTheHistoryButNotifiedOnceAnHour(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan := a.aliWithFarhan(t)
	lahore, urdu := a.city(t, "Lahore"), a.option(t, "language", "Urdu")
	sections := []struct{ url, body string }{
		{basicsURL, basics(lahore, map[string]any{"firstName": "Ali"})},
		{workURL, `{"jobTitle":"Engineer"}`},
		{languagesURL, `{"heightCm":180,"languages":[{"languageId":"` + urdu + `","level":"native"}]}`},
		{textsURL, `{"aboutMe":"I like books.","lookingFor":"Kindness."}`},
		{religionURL, `{"sect":"sunni","beard":false}`},
		{maritalURL, `{"maritalStatus":"never_married","hasChildren":false}`},
		{familyURL, `{"relocation":"willing","relocationCountries":["GB"]}`},
		{careerURL, `{"smoking":"never"}`},
	}
	for _, section := range sections {
		a.save(t, "PUT", section.url, farhan, section.body)
	}
	a.save(t, "PUT", preferencesURL+"/age", farhan, `{"min":25}`)
	first, second := a.addPhoto(t, farhan), a.addPhoto(t, farhan)
	a.save(t, "PUT", photosURL+"/order", farhan, ids(second.ID, first.ID))
	want := []string{
		"Farhan photos_reordered",
		"Farhan photo_added",
		"Farhan photo_added",
		"Farhan preferences_changed age",
		"Farhan profile_changed smoking",
		"Farhan profile_changed relocation relocationCountries",
		"Farhan profile_changed hasChildren maritalStatus",
		"Farhan profile_changed beard sect",
		"Farhan profile_changed aboutMe lookingFor",
		"Farhan profile_changed heightCm languages",
		"Farhan profile_changed jobTitle",
		"Farhan profile_changed city lastName nationalities origin",
	}
	a.expectHistory(t, ali, want...)
	a.notices.Expect(t, aliIsTold)

	// The same again changes nothing, so there is nothing to see, also an hour later.
	a.exec(t, "UPDATE candidates SET changes_notified_at = now() - interval '1 hour'")
	for _, section := range sections {
		a.save(t, "PUT", section.url, farhan, section.body)
	}
	a.save(t, "PUT", preferencesURL+"/age", farhan, `{"min":25}`)
	a.save(t, "DELETE", preferencesURL+"/heightCm", farhan, "") // there is none
	a.save(t, "PUT", photosURL+"/order", farhan, ids(second.ID, first.ID))
	expect(t, a.send("DELETE", photosURL+"/"+a.query(t, "SELECT gen_random_uuid()::text"), farhan, ""), http.StatusNotFound,
		`{"errors":[],"message":"Photo not found.","statusCode":404}`)
	expectFieldError(t, a.send("PUT", careerURL, farhan, `{"smoking":"often"}`), "smoking", optionProblem)
	a.expectHistory(t, ali, want...)
	a.notices.Expect(t)

	a.save(t, "DELETE", photosURL+"/"+first.ID, farhan, "")
	a.notices.Expect(t, aliIsTold)
	a.save(t, "DELETE", preferencesURL+"/age", farhan, "")
	a.save(t, "PUT", languagesURL, farhan, `{"heightCm":180,"languages":[{"languageId":"`+urdu+`","level":"fluent"}]}`)
	a.notices.Expect(t)
	a.expectHistory(t, ali, append([]string{
		"Farhan profile_changed languages", "Farhan preferences_changed age", "Farhan photo_removed",
	}, want...)...)
}

func TestPrivacySettingsAndThePhoneNumberAreNotInTheHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan := a.aliWithFarhan(t)
	photo := a.addPhoto(t, ali)

	for _, change := range changes {
		a.save(t, change.method, change.url, ali, change.body)
	}
	a.save(t, "PUT", visibilityURL(photo.ID), ali, `{"visibility":"only_me"}`)

	a.expectHistory(t, farhan, "Ali photo_added")
}

func TestADraftHasAHistoryButNobodyToNotify(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")

	a.save(t, "PUT", religionURL, farhan, `{"sect":"sunni"}`)

	a.expectHistory(t, farhan, "Farhan profile_changed sect")
	a.notices.Expect(t)
}

func TestAFirstAnswerBeforeTheBasicsIsTheOnlyChange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	a.save(t, "PUT", religionURL, hafsa, `{"sect":"sunni"}`) // no name yet, and her country is from sign-up
	a.save(t, "PUT", basicsURL, hafsa, basics(a.city(t, "Lahore"), nil))

	a.expectHistory(t, hafsa, "Hafsa Khan profile_changed city firstName lastName nationalities origin", "Hafsa Khan profile_changed sect")
}

func TestTheHistoryHas50EntriesOnAPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _ := a.aliWithFarhan(t)
	a.exec(t, `INSERT INTO profile_history (candidate_id, account_id, action, fields, created_at)
		SELECT candidates.id, account_id, 'photo_added', '{}', now() - n * interval '1 minute' FROM candidates, generate_series(1, 51) n`)

	for page, want := range map[string]int{"": 50, "?page=1": 50, "?page=2": 1, "?page=3": 0} {
		res := a.send("GET", historyURL+page, ali, "")
		var history struct {
			Data []any
			Meta struct{ Page, PageSize, Total int }
		}
		if err := json.Unmarshal(res.Body.Bytes(), &history); err != nil || history.Data == nil || len(history.Data) != want || history.Meta.Total != 51 {
			t.Errorf("%q: expected %d of 51 entries, got %d %s", page, want, res.Code, res.Body)
		}
	}
	for _, page := range []string{"0", "-1", "two", "99999999999"} {
		expectFieldError(t, a.send("GET", historyURL+"?page="+page, ali, ""), "page", "Please enter a page number from 1.")
	}
}

func TestOnlyPeopleWithAccessReadTheHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan := a.aliWithFarhan(t)
	a.save(t, "PUT", religionURL, farhan, `{"sect":"sunni"}`)
	hafsa := a.candidate(t, "hafsa", "female")

	a.allow(t, "wali", "{read_conversations}")
	a.expectHistory(t, farhan, "Farhan profile_changed sect") // every role may read it
	a.expectHistory(t, hafsa)                                 // her own, which is empty
	if res := a.send("GET", historyURL, "", ""); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if res := a.send(method, historyURL, farhan, "{}"); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: expected 405, got %d %s", method, res.Code, res.Body)
		}
	}

	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	expect(t, a.send("GET", historyURL, farhan, ""), http.StatusConflict, noProfile)
	a.expectHistory(t, ali, "Farhan profile_changed sect") // his changes stay

	a.pool.Close()
	expect(t, a.send("GET", historyURL, ali, ""), http.StatusInternalServerError,
		`{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`)
}
