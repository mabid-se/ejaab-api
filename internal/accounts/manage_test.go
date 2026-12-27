package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	historyURL = "/api/v1/profile/history"
	textsURL   = "/api/v1/profile/texts"

	threeAlready     = `{"errors":[],"message":"You can have up to 3 representatives. Please remove one first.","statusCode":409}`
	wrongHelper      = `{"errors":[],"message":"Please use a representative account that doesn't manage a profile yet.","statusCode":409}`
	nothingToConfirm = `{"errors":[],"message":"There is nothing to confirm.","statusCode":409}`
	someoneWaits     = "ali@example.com: Someone is waiting for your confirmation."
	profileUpdated   = "ali@example.com: There is an update to your profile."
	aliAsksAssistant = `{"candidateFirstName":"Ali","kind":"representative","role":"assistant"}`
)

// invite makes a link for a new representative. It returns the address with which Ali
// changes, confirms or removes them, and the token of the link.
func (a *app) invite(t *testing.T, candidate, role string) (url, token string) {
	t.Helper()
	res := a.send("POST", rolesURL, candidate, `{"role":"`+role+`"}`)
	var link struct {
		ID, URL   string
		ExpiresAt time.Time
	}
	if err := json.Unmarshal(res.Body.Bytes(), &link); err != nil || res.Code != http.StatusCreated || link.ID == "" {
		t.Fatalf("expected 201 and a link, got %d %s", res.Code, res.Body)
	}
	token, ok := strings.CutPrefix(link.URL, "https://ejaab.app/link/")
	if !ok || len(token) < 40 {
		t.Fatalf("expected our address and a long token, got %s", link.URL)
	}
	if left := time.Until(link.ExpiresAt); left < 14*24*time.Hour-time.Minute || left > 14*24*time.Hour+time.Minute {
		t.Errorf("expected a link for 14 days, got %s", left)
	}
	return rolesURL + "/" + link.ID, token
}

// helps signs up a representative called Farhan Ahmed who accepts this link as mother.
func (a *app) helps(t *testing.T, email, link string) (token string) {
	t.Helper()
	token = a.representative(t, email)
	expect(t, a.send("POST", acceptURL, token, asMother(link)), http.StatusNoContent, "")
	return token
}

func asMother(token string) string { return `{"token":"` + token + `","relationship":"mother"}` }

// candidateAli signs up Ali without any representative.
func (a *app) candidateAli(t *testing.T) string {
	t.Helper()
	ali := a.signUp(t, "ali@example.com")
	a.choose(t, ali, "candidate")
	a.saveDetails(t, ali, "male", "2001-03-15")
	a.exec(t, "UPDATE candidates SET first_name = 'Ali' FROM accounts WHERE accounts.id = account_id AND email = 'ali@example.com'")
	return ali
}

// expectList checks the representatives of a candidate, each written as "Farhan Ahmed
// mother assistant waiting". An open link has no name and relationship: "null null".
func (a *app) expectList(t *testing.T, candidate string, want ...string) {
	t.Helper()
	res := a.send("GET", rolesURL, candidate, "")
	var list struct {
		Data []struct {
			Name, Relationship *string
			Role, Status       string
		}
		Meta struct{ Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
		t.Fatalf("expected a list, got %d %s", res.Code, res.Body)
	}
	text := func(value *string) string {
		if value == nil {
			return "null"
		}
		return *value
	}
	var got []string
	for _, one := range list.Data {
		got = append(got, text(one.Name)+" "+text(one.Relationship)+" "+one.Role+" "+one.Status)
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") || list.Meta.Total != len(want) {
		t.Errorf("expected %q, got %q of %d", want, got, list.Meta.Total)
	}
}

// expectActions checks the actions in the history, newest first, each as "Ali role_changed".
func (a *app) expectActions(t *testing.T, token string, want ...string) {
	t.Helper()
	res := a.send("GET", historyURL, token, "")
	var history struct {
		Data []struct {
			By     struct{ Name string }
			Action string
			Fields []string
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &history); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and the history, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, entry := range history.Data {
		got = append(got, strings.TrimSpace(entry.By.Name+" "+entry.Action+" "+strings.Join(entry.Fields, " ")))
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("expected the history %q, got %q", want, got)
	}
}

func TestARepresentativeHasAccessOnlyAfterTheCandidateConfirms(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)

	url, link := a.invite(t, ali, "assistant")
	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusOK, aliAsksAssistant)
	a.expectList(t, ali, "null null assistant invited")
	a.expectCount(t, 0, "links WHERE encode(token_hash, 'escape') = '"+link+"'") // only scrambled
	expect(t, a.send("POST", url+"/confirm", ali, ""), http.StatusConflict, nothingToConfirm)

	mother := a.helps(t, "mother@example.com", link)
	a.notices.Expect(t, someoneWaits)
	a.expectList(t, ali, "Farhan Ahmed mother assistant waiting")
	a.expectClosed(t, link, mother)
	for _, address := range []string{"/api/v1/profile", historyURL, rolesURL} {
		expect(t, a.send("GET", address, mother, ""), http.StatusConflict, noProfile)
	}
	expect(t, a.send("PUT", textsURL, mother, `{"aboutMe":"I like books."}`), http.StatusConflict, noProfile)
	expect(t, a.send("POST", url+"/confirm", mother, ""), http.StatusConflict, noProfile)
	const waiting = `{"candidate":{"consentStatus":"not_needed","firstName":"Ali","permissions":["browse","shortlist"],` +
		`"relationship":"mother","role":"assistant","status":"waiting"},"firstName":"Farhan","lastName":"Ahmed"}`
	a.expectRepresentative(t, mother, waiting)

	expect(t, a.send("POST", url+"/confirm", ali, ""), http.StatusNoContent, "")
	if res := a.send("GET", "/api/v1/profile", mother, ""); res.Code != http.StatusOK {
		t.Errorf("expected access at once, got %d %s", res.Code, res.Body)
	}
	a.expectRepresentative(t, mother, strings.Replace(waiting, `"status":"waiting"`, `"status":"active"`, 1))
	a.expectList(t, ali, "Farhan Ahmed mother assistant active")
	expect(t, a.send("POST", url+"/confirm", ali, ""), http.StatusConflict, nothingToConfirm)
	a.expectActions(t, mother, "Ali representative_added", "Ali representative_invited")
}

func TestARoleCanBeChangedBeforeTheyHaveAccess(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)
	url, link := a.invite(t, ali, "assistant")

	if res := a.send("PATCH", url, ali, `{"role":"wali"}`); res.Code != http.StatusOK ||
		!strings.Contains(res.Body.String(), `"name":null,"permissions":["read_conversations"],"relationship":null,"role":"wali","status":"invited"}`) {
		t.Errorf("expected an open link for a wali, got %d %s", res.Code, res.Body)
	}
	if res := a.send("PATCH", url, ali, `{"role":"wali"}`); res.Code != http.StatusOK { // the same again
		t.Errorf("expected 200, got %d %s", res.Code, res.Body)
	}

	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusOK, strings.Replace(aliAsksAssistant, "assistant", "wali", 1))
	a.expectActions(t, ali, "Ali role_changed", "Ali representative_invited")
}

func TestThreeRepresentativesAtMost(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, _, _ := a.aliAndFarhan(t) // one is active
	waits, link := a.invite(t, ali, "wali")
	a.helps(t, "mother@example.com", link)
	_, open := a.invite(t, ali, "assistant")

	expect(t, a.send("POST", rolesURL, ali, `{"role":"assistant"}`), http.StatusConflict, threeAlready)
	a.expectList(t, ali, "Farhan Ahmed father full_manager active", "Farhan Ahmed mother wali waiting", "null null assistant invited")

	// Each of these makes room for one: removing, refusing the link, and a link that is too old.
	expect(t, a.send("DELETE", waits, ali, ""), http.StatusNoContent, "")
	_, second := a.invite(t, ali, "assistant")
	expect(t, a.send("POST", rolesURL, ali, `{"role":"assistant"}`), http.StatusConflict, threeAlready)
	expect(t, a.send("POST", declineURL, "", only(open)), http.StatusNoContent, "")
	a.expectClosed(t, open, a.signUp(t, "someone@example.com"))
	a.invite(t, ali, "assistant")
	expect(t, a.send("POST", rolesURL, ali, `{"role":"assistant"}`), http.StatusConflict, threeAlready)
	a.exec(t, "UPDATE links SET expires_at = now()")
	a.expectClosed(t, second, a.signUp(t, "other@example.com"))
	a.expectList(t, ali, "Farhan Ahmed father full_manager active")
	a.invite(t, ali, "assistant")
	a.invite(t, ali, "assistant")

	a.expectCount(t, 0, "candidates WHERE deleted_at IS NOT NULL") // refusing doesn't touch the profile
}

func TestOfTwoInvitationsAtTheSameMomentOnlyOneIsTheThird(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)
	a.invite(t, ali, "assistant")
	a.invite(t, ali, "assistant")

	var answers [2]*httptest.ResponseRecorder
	var both sync.WaitGroup
	for i := range answers {
		both.Go(func() { answers[i] = a.send("POST", rolesURL, ali, `{"role":"wali"}`) })
	}
	both.Wait()

	if answers[0].Code != http.StatusCreated {
		answers[0], answers[1] = answers[1], answers[0]
	}
	if answers[0].Code != http.StatusCreated {
		t.Errorf("expected one link, got %d %s", answers[0].Code, answers[0].Body)
	}
	expect(t, answers[1], http.StatusConflict, threeAlready)
	a.expectCount(t, 3, "representative_links")
}

func TestOnlyAFreeRepresentativeAccountCanAccept(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)
	_, link := a.invite(t, ali, "assistant")
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	// She needs a name first, because whoever opens the link must see who asks.
	expect(t, a.send("POST", rolesURL, hafsa, `{"role":"assistant"}`), http.StatusConflict, nameFirst)
	a.exec(t, "UPDATE candidates SET first_name = 'Hafsa' WHERE first_name IS NULL")
	hafsaURL, hafsaLink := a.invite(t, hafsa, "assistant")
	waits := a.helps(t, "waits@example.com", hafsaLink)
	newcomer, unnamed := a.signUp(t, "newcomer@example.com"), a.signUp(t, "unnamed@example.com")
	a.choose(t, unnamed, "representative")

	for name, token := range map[string]string{
		"manages a profile": a.withDraft(t, "bilal@example.com"), "waits for another": waits,
		"candidate": hafsa, "the candidate himself": ali, "no type yet": newcomer,
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.send("POST", acceptURL, token, asMother(link)), http.StatusConflict, wrongHelper)
		})
	}
	expect(t, a.send("POST", acceptURL, unnamed, asMother(link)), http.StatusConflict, nameFirst)
	expect(t, a.send("POST", acceptURL, "", asMother(link)), http.StatusUnauthorized, logInAgain)
	free := a.representative(t, "free@example.com")
	for _, body := range []string{only(link), agree(link), `{"token":"` + link + `","relationship":"son"}`} {
		expect(t, a.send("POST", acceptURL, free, body), http.StatusBadRequest, fieldError("relationship", "Please choose one of the options."))
	}

	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusOK, aliAsksAssistant) // it still works
	expect(t, a.send("POST", acceptURL, free, asMother(link)), http.StatusNoContent, "")

	// Someone who waits can't start a draft, until they are removed.
	expect(t, a.send("POST", draftURL, waits, draft(nil)), http.StatusConflict, alreadyManages)
	expect(t, a.send("DELETE", hafsaURL, hafsa, ""), http.StatusNoContent, "")
	expect(t, a.send("POST", draftURL, waits, draft(nil)), http.StatusCreated, "")
}

func TestOfTwoPeopleWithTheSameLinkOnlyOneWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)
	_, link := a.invite(t, ali, "assistant")
	people := []string{a.representative(t, "mother@example.com"), a.representative(t, "aunt@example.com")}

	answers := make([]*httptest.ResponseRecorder, 2)
	var both sync.WaitGroup
	for i, person := range people {
		both.Go(func() { answers[i] = a.send("POST", acceptURL, person, asMother(link)) })
	}
	both.Wait()

	if answers[0].Code != http.StatusNoContent {
		answers[0], answers[1] = answers[1], answers[0]
	}
	expect(t, answers[0], http.StatusNoContent, "")
	expect(t, answers[1], http.StatusGone, linkClosed)
	a.expectList(t, ali, "Farhan Ahmed mother assistant waiting")
}

func TestARemovedRepresentativeLosesAccessAtOnceAndIsTold(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)
	expect(t, a.send("PUT", textsURL, farhan, `{"aboutMe":"I like books."}`), http.StatusNoContent, "")
	a.notices.Expect(t, profileUpdated)

	expect(t, a.send("DELETE", url, ali, ""), http.StatusNoContent, "")

	a.notices.Expect(t, "farhan@example.com: Your access to a profile has changed.")
	expect(t, a.send("PUT", textsURL, farhan, `{"aboutMe":"I like tea."}`), http.StatusConflict, noProfile)
	expect(t, a.send("GET", historyURL, farhan, ""), http.StatusConflict, noProfile)
	a.expectRepresentative(t, farhan, noCandidateYet)
	a.expectList(t, ali)
	a.expectActions(t, ali, "Ali Ahmed representative_removed", "Farhan Ahmed profile_changed aboutMe")
	expect(t, a.send("DELETE", url, ali, ""), http.StatusNotFound, noRepresentative)
	a.expectCount(t, 1, "representative_links WHERE status = 'ended' AND ended_at IS NOT NULL")

	// He can come back with a new link.
	again, link := a.invite(t, ali, "assistant")
	expect(t, a.send("POST", acceptURL, farhan, asMother(link)), http.StatusNoContent, "")
	expect(t, a.send("POST", again+"/confirm", ali, ""), http.StatusNoContent, "")
	a.expectList(t, ali, "Farhan Ahmed mother assistant active")
}

func TestRemovingAlsoCancelsAnOpenLinkAndSomeoneWhoWaits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)
	open, openLink := a.invite(t, ali, "assistant")
	waits, link := a.invite(t, ali, "wali")
	mother := a.helps(t, "mother@example.com", link)
	a.notices.Expect(t, someoneWaits)

	expect(t, a.send("DELETE", open, ali, ""), http.StatusNoContent, "")
	a.notices.Expect(t) // nobody has the link yet, as far as we know
	a.expectClosed(t, openLink, a.representative(t, "aunt@example.com"))

	expect(t, a.send("DELETE", waits, ali, ""), http.StatusNoContent, "")
	a.notices.Expect(t, "mother@example.com: Your access to a profile has changed.")
	a.expectRepresentative(t, mother, noCandidateYet)
	expect(t, a.send("POST", waits+"/confirm", ali, ""), http.StatusNotFound, noRepresentative)
	a.expectList(t, ali)
}

func TestOnlyTheCandidateAddsConfirmsAndRemoves(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	sendAll := func(token string, status int, want string) {
		t.Helper()
		expect(t, a.send("POST", rolesURL, token, `{"role":"owner"}`), status, want)
		expect(t, a.send("POST", url+"/confirm", token, ""), status, want)
		expect(t, a.send("DELETE", url, token, ""), status, want)
	}

	sendAll(farhan, http.StatusForbidden, onlyCandidateMay)
	sendAll(hafsa, http.StatusConflict, noProfile) // no gender and date of birth yet
	sendAll("", http.StatusUnauthorized, logInAgain)
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	for _, other := range []string{url, rolesURL + "/22222222-2222-4222-8222-222222222222", rolesURL + "/farhan"} {
		expect(t, a.send("POST", other+"/confirm", hafsa, ""), http.StatusNotFound, noRepresentative)
		expect(t, a.send("DELETE", other, hafsa, ""), http.StatusNotFound, noRepresentative)
	}
	for _, body := range []string{`{}`, `{"role":""}`, `{"role":"owner"}`} {
		expect(t, a.send("POST", rolesURL, ali, body), http.StatusBadRequest, fieldError("role", roleProblemText))
	}
	a.expectList(t, ali, "Farhan Ahmed father full_manager active")
	a.expectActions(t, ali)

	a.pool.Close()
	expect(t, a.send("POST", rolesURL, ali, `{"role":"wali"}`), http.StatusInternalServerError, serverError)
	expect(t, a.send("POST", url+"/confirm", ali, ""), http.StatusInternalServerError, serverError)
	expect(t, a.send("DELETE", url, ali, ""), http.StatusInternalServerError, serverError)
}

func TestACorrectedGenderOrDateOfBirthIsInTheHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	a.exec(t, "UPDATE candidates SET beard = true")
	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"female"}`), http.StatusNoContent, "")
	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"male","relationship":"uncle"}`), http.StatusNoContent, "")
	expect(t, a.send("PATCH", draftURL, farhan, `{"gender":"male","relationship":"father"}`), http.StatusNoContent, "") // no answer changed
	ali := a.joins(t, farhan, "ali@example.com")

	a.saveDetails(t, ali, "male", "2001-03-15") // the same
	a.saveDetails(t, ali, "male", "2001-03-16")

	a.expectActions(t, ali, "Ali Ahmed profile_changed dateOfBirth", "Farhan Ahmed profile_changed gender",
		"Farhan Ahmed profile_changed beard gender")
	a.notices.Expect(t)
}

func TestTwoChangesByTheSamePersonNeverBlockEachOther(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidateAli(t)

	// Ali changes his profile, and before that is finished he corrects his date of birth.
	// The correction has his account by now and waits for the profile.
	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), "SELECT FROM candidates FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	answer := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		answer <- a.send("PUT", "/api/v1/account/candidate", ali, `{"gender":"male","dateOfBirth":"2000-05-31"}`)
	}()
	for tries := 0; ; tries++ {
		var waits bool
		err := a.pool.QueryRow(t.Context(), "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))",
			int32(tx.Conn().PgConn().PID())).Scan(&waits)
		if err != nil || tries == 500 {
			t.Fatalf("the correction never waited: %v", err)
		}
		if waits {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The history entry of the first change points to his account.
	_, err = tx.Exec(t.Context(), `INSERT INTO profile_history (candidate_id, account_id, action, fields)
		SELECT id, account_id, 'profile_changed', '{aboutMe}' FROM candidates`)
	if err != nil {
		t.Fatalf("the two changes block each other: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect(t, <-answer, http.StatusNoContent, "")
	a.expectActions(t, ali, "Ali profile_changed dateOfBirth", "Ali profile_changed aboutMe")
}
