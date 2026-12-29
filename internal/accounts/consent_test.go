package accounts

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	linkURL    = "/api/v1/representative/consent-link"
	viewURL    = "/api/v1/links/view"
	acceptURL  = "/api/v1/links/accept"
	declineURL = "/api/v1/links/decline"

	aliByHisFather = `{"candidateFirstName":"Ali","kind":"consent","relationship":"father","representativeName":"Farhan Ahmed"}`
	linkClosed     = `{"errors":[],"message":"This link no longer works. Please ask for a new one.","statusCode":410}`
	wrongAccount   = `{"errors":[],"message":"Please log in with the candidate's own account.","statusCode":409}`
	noDraft        = `{"errors":[],"message":"There is no draft that needs consent.","statusCode":409}`
	tooManyLinks   = `{"errors":[],"message":"Too many links today. Please try again tomorrow.","statusCode":429}`
	emailNotSent   = `{"errors":[],"message":"We could not send the email. Please try again.","statusCode":503}`
)

// fakeEmail stands in for Resend and keeps the emails.
type fakeEmail struct {
	url string

	mu   sync.Mutex
	down bool
	sent []struct {
		To   []string
		Text string
	}
}

func newFakeEmail(t *testing.T) *fakeEmail {
	t.Helper()
	fake := &fakeEmail{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if fake.down {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fake.sent = append(fake.sent, struct {
			To   []string
			Text string
		}{})
		if err := json.NewDecoder(r.Body).Decode(&fake.sent[len(fake.sent)-1]); err != nil {
			t.Errorf("wrong email request: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

// newLink makes a consent link and returns its address and its token.
func (a *app) newLink(t *testing.T, representative, body string) (address, token string) {
	t.Helper()
	res := a.send("POST", linkURL, representative, body)
	var link struct {
		URL       string
		ExpiresAt time.Time
	}
	if err := json.Unmarshal(res.Body.Bytes(), &link); err != nil || res.Code != http.StatusCreated {
		t.Fatalf("expected 201 and a link, got %d %s", res.Code, res.Body)
	}
	token, ok := strings.CutPrefix(link.URL, "https://ejaab.app/link/")
	if !ok || len(token) < 40 {
		t.Fatalf("expected our address and a long token, got %s", link.URL)
	}
	if left := time.Until(link.ExpiresAt); left < 14*24*time.Hour-time.Minute || left > 14*24*time.Hour+time.Minute {
		t.Errorf("expected a link for 14 days, got %s", left)
	}
	return link.URL, token
}

// link makes a consent link that is not emailed, and returns its token.
func (a *app) link(t *testing.T, representative string) string {
	t.Helper()
	_, token := a.newLink(t, representative, "{}")
	return token
}

func only(token string) string  { return `{"token":"` + token + `"}` }
func agree(token string) string { return `{"token":"` + token + `","agreed":true}` }

func (a *app) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// expectWorks checks that a link still shows Ali's draft.
func (a *app) expectWorks(t *testing.T, link string) {
	t.Helper()
	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusOK, aliByHisFather)
}

// expectClosed checks that nobody can do anything with a link.
func (a *app) expectClosed(t *testing.T, link, user string) {
	t.Helper()
	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusGone, linkClosed)
	expect(t, a.send("POST", acceptURL, user, agree(link)), http.StatusGone, linkClosed)
	expect(t, a.send("POST", declineURL, "", only(link)), http.StatusGone, linkClosed)
}

// expectJoined checks the account of Ali after he agreed.
func (a *app) expectJoined(t *testing.T, token, dateOfBirth string) {
	t.Helper()
	expect(t, a.send("GET", "/api/v1/account", token, ""), http.StatusOK,
		`{"analyticsConsent":null,"candidate":{"dateOfBirth":"`+dateOfBirth+`","gender":"male"},"country":"PK","representative":null,"type":"candidate","verificationNeeded":["candidate"]}`)
}

func TestARepresentativeGetsALinkToShare(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")

	_, token := a.newLink(t, farhan, `{"email":null}`)

	a.expectWorks(t, token)
	a.expectWorks(t, token) // looking doesn't use it up
	if len(a.email.sent) != 0 {
		t.Errorf("expected no email, got %v", a.email.sent)
	}
	a.expectCount(t, 0, "links WHERE encode(token_hash, 'escape') = '"+token+"'") // only scrambled
}

func TestTheLinkIsAlsoEmailedWhenAsked(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")

	address, token := a.newLink(t, farhan, `{"email":" Ali@Example.com "}`)

	if len(a.email.sent) != 1 || strings.Join(a.email.sent[0].To, " ") != "ali@example.com" ||
		!strings.Contains(a.email.sent[0].Text, address) || !strings.Contains(a.email.sent[0].Text, "Farhan Ahmed") {
		t.Errorf("expected one email to Ali with the link, got %v", a.email.sent)
	}
	a.expectWorks(t, token)

	expect(t, a.send("POST", linkURL, farhan, `{"email":"ali"}`), http.StatusBadRequest,
		fieldError("email", "Please enter a valid email address."))
	a.expectWorks(t, token) // the wrong request didn't replace it
}

func TestAnEmailThatFailsCanBeTriedAgain(t *testing.T) {
	// Not parallel: it reads the log, which every test shares.
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	old := a.link(t, farhan)
	var logs bytes.Buffer
	normal := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(normal) })
	a.email.down = true

	for range 6 { // failed ones don't count for the limit
		expect(t, a.send("POST", linkURL, farhan, `{"email":"ali@example.com"}`), http.StatusServiceUnavailable, emailNotSent)
	}

	a.expectWorks(t, old)
	if !strings.Contains(logs.String(), "resend answered 500") {
		t.Errorf("expected the reason in the log, got %q", logs.String())
	}
	for _, private := range []string{"ali@example.com", "Farhan", "ejaab.app/link"} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("%q must not be in the log: %q", private, logs.String())
		}
	}
	a.email.down = false
	_, token := a.newLink(t, farhan, `{"email":"ali@example.com"}`)
	a.expectWorks(t, token)
}

func TestOnlyTheRepresentativeOfADraftGetsALink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan@example.com")
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")

	expect(t, a.send("POST", linkURL, "", "{}"), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("POST", linkURL, hafsa, "{}"), http.StatusConflict, onlyRepresentative)
	expect(t, a.send("POST", linkURL, farhan, "{}"), http.StatusConflict, noDraft)

	expect(t, a.send("POST", draftURL, farhan, draft(nil)), http.StatusCreated, "")
	a.joins(t, farhan, "ali@example.com")
	expect(t, a.send("POST", linkURL, farhan, "{}"), http.StatusConflict, noDraft)
}

func TestTheProfileBelongsToTheCandidateAfterTheyAgree(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan, bilal := a.withDraft(t, "farhan@example.com"), a.withDraft(t, "bilal@example.com")
	ali := a.signUp(t, "ali@example.com") // he has not chosen a type or a country
	link, bilals := a.link(t, farhan), a.link(t, bilal)

	expect(t, a.send("POST", acceptURL, ali, agree(link)), http.StatusNoContent, "")

	a.expectJoined(t, ali, "2001-03-15")
	a.expectRepresentative(t, farhan, strings.Replace(aliAsSon, "waiting", "selfie_needed", 1))
	a.expectCount(t, 1, `consents
		JOIN accounts ON accounts.id = consents.account_id AND accounts.email = 'ali@example.com'
		JOIN accounts AS fathers ON fathers.id = consents.representative_id AND fathers.email = 'farhan@example.com'
		JOIN candidates ON candidates.id = consents.candidate_id AND candidates.account_id = accounts.id
		WHERE relationship = 'father' AND consents.created_at > now() - interval '1 minute'
			AND consent_text = 'I agree to this profile, and I agree that Farhan Ahmed manages it for me.'`)
	a.expectCount(t, 1, "consents")
	a.expectClosed(t, link, ali)

	a.expectRepresentative(t, bilal, aliAsSon) // the other draft still waits
	a.expectWorks(t, bilals)

	a.exec(t, "INSERT INTO identity_files (candidate_id, selfie_file) SELECT id, gen_random_uuid() FROM candidates")
	a.expectRepresentative(t, farhan, strings.Replace(aliAsSon, "waiting", "complete", 1))
	a.expectRepresentative(t, bilal, aliAsSon)
}

func TestACountryFromSignUpStays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	ali := a.signUp(t, "ali@example.com")
	a.exec(t, "UPDATE accounts SET country = 'GB' WHERE email = 'ali@example.com'")

	expect(t, a.send("POST", acceptURL, ali, agree(a.link(t, farhan))), http.StatusNoContent, "")

	a.expectCount(t, 1, "accounts WHERE email = 'ali@example.com' AND type = 'candidate' AND country = 'GB'")
}

func TestAgreeingNeedsAClearYesAndALogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	ali, link := a.signUp(t, "ali@example.com"), a.link(t, farhan)

	expect(t, a.send("POST", acceptURL, "", agree(link)), http.StatusUnauthorized, logInAgain)
	for _, body := range []string{only(link), `{"agreed":false,"token":"` + link + `"}`} {
		expect(t, a.send("POST", acceptURL, ali, body), http.StatusBadRequest, fieldError("agreed", "Please agree first."))
	}
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'ali@example.com'")
	expect(t, a.send("POST", acceptURL, ali, agree(link)), http.StatusUnauthorized, logInAgain)

	a.expectWorks(t, link)
	a.expectCount(t, 0, "consents")
}

func TestRefusingNeedsNoLoginAndHidesTheDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan, bilal := a.withDraft(t, "farhan@example.com"), a.withDraft(t, "bilal@example.com")
	ali, link := a.signUp(t, "ali@example.com"), a.link(t, farhan)

	expect(t, a.send("POST", declineURL, "", only(link)), http.StatusNoContent, "")

	a.expectRepresentative(t, farhan, noCandidateYet)
	a.expectRepresentative(t, bilal, aliAsSon)
	a.expectCount(t, 1, "candidates WHERE deleted_at IS NOT NULL") // kept for 1 year, as a cancelled draft
	a.expectCount(t, 0, "consents")
	a.expectClosed(t, link, ali)
	a.expectType(t, ali, "null")
}

func TestALinkStopsWorking(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]func(t *testing.T, a *app, farhan string){
		"after 14 days": func(t *testing.T, a *app, _ string) {
			a.exec(t, "UPDATE links SET created_at = created_at - interval '14 days', expires_at = expires_at - interval '14 days'")
		},
		"when there is a newer one": func(t *testing.T, a *app, farhan string) {
			a.expectWorks(t, a.link(t, farhan))
		},
		"when the draft is cancelled": func(t *testing.T, a *app, farhan string) {
			expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			farhan := a.withDraft(t, "farhan@example.com")
			ali, link := a.signUp(t, "ali@example.com"), a.link(t, farhan)

			stop(t, a, farhan)

			a.expectClosed(t, link, ali)
			a.expectCount(t, 0, "consents")
		})
	}
}

func TestAnUnknownLinkDoesNotWork(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.link(t, a.withDraft(t, "farhan@example.com"))
	ali := a.signUp(t, "ali@example.com")

	a.expectClosed(t, "", ali)
	a.expectClosed(t, "not-a-token", ali)
	for _, address := range []string{viewURL, declineURL} {
		expect(t, a.send("POST", address, "", "no JSON"), http.StatusBadRequest,
			`{"errors":[],"message":"The request could not be read.","statusCode":400}`)
	}
}

func TestTheWrongPersonCannotTakeTheProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	bilal := a.signUp(t, "bilal@example.com")
	a.choose(t, bilal, "representative") // without a name yet
	link := a.link(t, farhan)

	for _, wrong := range []string{farhan, hafsa, bilal} {
		expect(t, a.send("POST", acceptURL, wrong, agree(link)), http.StatusConflict, wrongAccount)
	}

	a.expectCount(t, 0, "consents")
	a.expectAccount(t, hafsa, `{"dateOfBirth":"2000-05-31","gender":"female"}`, `"candidate"`)
	expect(t, a.send("POST", acceptURL, a.signUp(t, "ali@example.com"), agree(link)), http.StatusNoContent, "")
}

func TestTheSixthLinkInADayIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan, bilal := a.withDraft(t, "farhan@example.com"), a.withDraft(t, "bilal@example.com")
	for range 4 {
		a.link(t, farhan)
	}
	// Starting again doesn't give him more links.
	expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusNoContent, "")
	expect(t, a.send("POST", draftURL, farhan, draft(nil)), http.StatusCreated, "")
	fifth := a.link(t, farhan)

	expect(t, a.send("POST", linkURL, farhan, "{}"), http.StatusTooManyRequests, tooManyLinks)

	a.expectWorks(t, fifth)
	a.link(t, bilal) // everyone has their own limit
	a.exec(t, "UPDATE links SET created_at = created_at - interval '24 hours'")
	a.link(t, farhan)
}

func TestOfTwoAnswersAtTheSameMomentOnlyOneCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	ali, omar := a.signUp(t, "ali@example.com"), a.signUp(t, "omar@example.com")

	link := a.link(t, farhan)
	var answers [3]*httptest.ResponseRecorder
	var all sync.WaitGroup
	all.Go(func() { answers[0] = a.send("POST", acceptURL, ali, agree(link)) })
	all.Go(func() { answers[1] = a.send("POST", acceptURL, omar, agree(link)) })
	all.Go(func() { answers[2] = a.send("POST", declineURL, "", only(link)) })
	all.Wait()

	done := 0
	for _, answer := range answers {
		if answer.Code == http.StatusNoContent {
			done++
			continue
		}
		expect(t, answer, http.StatusGone, linkClosed)
	}
	if done != 1 {
		t.Errorf("expected exactly one answer to count, got %d", done)
	}
}

func TestLinksWhenTheDatabaseIsDown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.withDraft(t, "farhan@example.com")
	link := a.link(t, farhan)
	a.pool.Close()

	expect(t, a.send("POST", linkURL, farhan, "{}"), http.StatusInternalServerError, serverError)
	expect(t, a.send("POST", viewURL, "", only(link)), http.StatusInternalServerError, serverError)
	expect(t, a.send("POST", acceptURL, farhan, agree(link)), http.StatusInternalServerError, serverError)
	expect(t, a.send("POST", declineURL, "", only(link)), http.StatusInternalServerError, serverError)
}
