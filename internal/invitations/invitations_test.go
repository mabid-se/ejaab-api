package invitations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	testSecret  = "fake-secret-that-is-32-characters"
	sendURL     = "/api/v1/invitations"
	sentURL     = "/api/v1/invitations/sent"
	receivedURL = "/api/v1/invitations/received"
	nobody      = "99999999-9999-4999-8999-999999999999"

	newInvitation = ": You have a new invitation."
)

// refusal is the whole body of an error without fields.
func refusal(status, message string) string {
	return `{"errors":[],"message":"` + message + `","statusCode":` + status + `}`
}

var (
	logInAgain   = refusal("401", "Please log in again.")
	noPermission = refusal("403", "You do not have permission to do this.")
	verifyFirst  = refusal("403", "Please verify your identity first.")
	heMustVerify = refusal("403", "The candidate must verify their identity first.")
	notAvailable = refusal("404", "This profile is no longer available to you.")
	noProfile    = refusal("409", "There is no profile yet.")
	notAllowed   = refusal("409", "You can't send an invitation to this person.")
	notLive      = refusal("409", "Your profile must be live before you can send invitations.")
	alreadySent  = refusal("409", "You have already invited this person.")
	alreadyGot   = refusal("409", "This person has already invited you.")
	noneLeft     = refusal("429", "You have sent all invitations for today. Please try again tomorrow.")
	photosOff    = refusal("503", "Photos are not available right now. Please try again.")
)

// app is the invitations part of the API with its own database.
type app struct {
	handler  http.Handler
	pool     *pgxpool.Pool
	notifier notify.Service
	sent     testnotify.Fake
	now      time.Time // what the API reads as the time
}

func newApp(t *testing.T) *app {
	t.Helper()
	_, photos := testr2.New(t)
	return newAppWith(t, photos)
}

func newAppWith(t *testing.T, photos storage.Bucket) *app {
	t.Helper()
	pool := testdb.New(t)
	notifier, fake := testnotify.New(t, pool)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	a := &app{pool: pool, notifier: notifier, sent: fake, now: time.Now()}
	now := func() time.Time { return a.now }
	live := chat.NewLive(pool, storage.Bucket{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+sendURL, login.ForUser(Send(notifier, photos, now)))
	mux.HandleFunc("GET "+sentURL, login.ForUser(ListSent(pool, photos, now)))
	mux.HandleFunc("GET "+receivedURL, login.ForUser(ListReceived(pool, photos)))
	mux.HandleFunc("POST "+sendURL+"/{id}/accept", login.ForUser(Accept(notifier, photos, live)))
	mux.HandleFunc("POST "+sendURL+"/{id}/reject", login.ForUser(Reject(pool)))
	mux.HandleFunc("POST "+sendURL+"/{id}/withdraw", login.ForUser(Withdraw(pool)))
	mux.HandleFunc("GET "+connectionsURL, login.ForUser(ListConnections(pool, photos)))
	mux.HandleFunc("POST "+connectionsURL+"/{id}/end", login.ForUser(EndConnection(pool, live)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/block", login.ForUser(Exclude(pool, live, Blocked)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/block", login.ForUser(UndoExclude(pool, Blocked)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/hide", login.ForUser(Exclude(pool, live, HiddenFrom)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/hide", login.ForUser(UndoExclude(pool, HiddenFrom)))
	mux.HandleFunc("GET "+blockedURL, login.ForUser(ListExcluded(pool, Blocked)))
	mux.HandleFunc("GET "+hiddenFromURL, login.ForUser(ListExcluded(pool, HiddenFrom)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/visibility", login.ForUser(profiles.SetProfileVisibility(pool)))
	mux.HandleFunc("PUT "+foundMatchURL, login.ForUser(profiles.SetFoundMatch(pool)))
	mux.HandleFunc("GET "+privacyURL, login.ForUser(profiles.GetPrivacy(pool)))
	mux.HandleFunc("GET "+historyURL, login.ForUser(ListHistory(pool)))
	mux.HandleFunc("GET /api/v1/candidates/{id}", login.ForUser(matching.OpenProfile(pool, photos)))
	mux.HandleFunc("POST "+searchURL, login.ForUser(matching.Search(pool, photos)))
	mux.HandleFunc("GET "+recommendationsURL, login.ForUser(matching.ListRecommendations(pool, photos, now)))
	mux.HandleFunc("GET "+closeMatchesURL, login.ForUser(matching.ListCloseMatches(pool, photos, now)))
	mux.HandleFunc("GET "+shortlistURL, login.ForUser(matching.ListShortlist(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/shortlist", login.ForUser(matching.AddToShortlist(pool)))
	mux.HandleFunc("GET "+notInterestedURL, login.ForUser(matching.ListNotInterested(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/not-interested", login.ForUser(matching.MarkNotInterested(pool)))
	a.handler = httpx.Wrap(mux)
	return a
}

// query runs SQL that returns one text.
func (a *app) query(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var text string
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func email(name string) string { return strings.ToLower(name) + "@example.com" }

// signUp creates an account and returns an access token for it.
func (a *app) signUp(t *testing.T, name, accountType string) string {
	t.Helper()
	id := a.query(t, "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK') RETURNING id::text",
		email(name), accountType)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   id,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// candidate signs up someone of 26 with a live profile.
func (a *app) candidate(t *testing.T, name, gender string) string {
	t.Helper()
	token := a.signUp(t, name, "candidate")
	a.exec(t, `INSERT INTO candidates (account_id, first_name, last_name, gender, date_of_birth, nationalities, country,
			verification_status, approval_status)
		SELECT id, $2, 'Khan', $3, $4, '{PK}', 'PK', 'verified', 'approved' FROM accounts WHERE email = $1`,
		email(name), name, gender, time.Now().UTC().AddDate(-26, -1, 0))
	return token
}

// change sets columns of one candidate, written as SQL.
func (a *app) change(t *testing.T, name, columns string) {
	t.Helper()
	a.exec(t, "UPDATE candidates SET "+columns+" WHERE first_name = '"+name+"'")
}

func (a *app) id(t *testing.T, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM candidates WHERE first_name = $1", name)
}

// represent signs up a verified brother of a candidate, with the surname Ahmed.
func (a *app) represent(t *testing.T, name, candidate, role string, permissions ...string) string {
	t.Helper()
	token := a.signUp(t, name, "representative")
	a.exec(t, `INSERT INTO representatives (account_id, first_name, last_name, verification_status)
		SELECT id, $2, 'Ahmed', 'verified' FROM accounts WHERE email = $1`, email(name), name)
	a.exec(t, `INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
		SELECT candidates.id, accounts.id, 'brother', $3, $4 FROM candidates, accounts
		WHERE candidates.first_name = $2 AND accounts.email = $1`, email(name), candidate, role, permissions)
	return token
}

func (a *app) send(method, url, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// expect checks the status and the whole body of an answer.
func expect(t *testing.T, res *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != body {
		t.Errorf("expected %d %s, got %d %s", status, body, res.Code, got)
	}
}

// inviteID sends an invitation to the candidate with this ID.
func (a *app) inviteID(token, id string) *httptest.ResponseRecorder {
	return a.send("POST", sendURL, token, `{"candidateId":"`+id+`"}`)
}

// invite sends an invitation and expects that to work.
func (a *app) invite(t *testing.T, token, name string) invitation {
	t.Helper()
	res := a.inviteID(token, a.id(t, name))
	var sent invitation
	if err := json.Unmarshal(res.Body.Bytes(), &sent); err != nil || res.Code != http.StatusCreated {
		t.Fatalf("expected 201 and an invitation, got %d %s", res.Code, res.Body)
	}
	return sent
}

type invitation struct {
	ID, Status string
	Candidate  *struct{ ID, FirstName, Relation string }
	SentBy     *struct{ Name, Relationship string }
	SentAt     time.Time
}

// text writes an invitation as "Hafsa pending by Farhan, brother".
func (i invitation) text() string {
	text := i.Status
	if i.Candidate != nil {
		text = i.Candidate.FirstName + " " + text
	}
	if i.SentBy != nil {
		text += " by " + i.SentBy.Name + ", " + i.SentBy.Relationship
	}
	return text
}

// expectList checks the invitations in one of the lists, in this order.
func (a *app) expectList(t *testing.T, url, token string, want ...string) {
	t.Helper()
	res := a.send("GET", url, token, "")
	var list struct {
		Data []invitation
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	var got []string
	for _, one := range list.Data {
		got = append(got, one.text())
		if age := time.Since(one.SentAt); one.ID == "" || age < -time.Minute || age > time.Minute {
			t.Errorf("expected an ID and the moment of sending, got %+v", one)
		}
	}
	if !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("%s: expected %q, got %q and %+v", url, want, got, list.Meta)
	}
}

// AC-1
func TestACandidateInvitesSomeone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.expectList(t, sentURL, ali)
	a.expectList(t, receivedURL, hafsa)

	if sent := a.invite(t, ali, "Hafsa"); sent.text() != "Hafsa pending" || sent.ID == "" || sent.Candidate.Relation != "invited" {
		t.Errorf("expected the invitation to Hafsa, got %+v", sent)
	}
	a.sent.Expect(t, "hafsa@example.com"+newInvitation)
	a.invite(t, ali, "Sara")
	a.expectList(t, sentURL, ali, "Sara pending", "Hafsa pending") // the newest first
	a.expectList(t, receivedURL, hafsa, "Ali pending")
	a.expectList(t, receivedURL, ali)
	a.expectList(t, sentURL, hafsa)
}

// expectCanInvite opens a profile and checks what it says about inviting.
func (a *app) expectCanInvite(t *testing.T, token, name string, want bool) {
	t.Helper()
	res := a.send("GET", "/api/v1/candidates/"+a.id(t, name), token, "")
	var profile map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &profile); err != nil || res.Code != http.StatusOK || profile["canInvite"] != want {
		t.Errorf("%s: expected canInvite %v, got %d %s", name, want, res.Code, res.Body)
	}
}

// setLimit changes how many invitations can be sent each day.
func (a *app) setLimit(t *testing.T, limit string) {
	t.Helper()
	a.exec(t, "UPDATE settings SET value = $1 WHERE key = 'daily_invitations'", limit)
}

// women adds live profiles named Woman1, Woman2 and so on, and returns their IDs.
func (a *app) women(t *testing.T, count int) []string {
	t.Helper()
	var ids []string
	for i := range count {
		name := "Woman" + strconv.Itoa(i+1)
		a.candidate(t, name, "female")
		ids = append(ids, a.id(t, name))
	}
	return ids
}

// inviteAll invites each of these people and expects that to work.
func (a *app) inviteAll(t *testing.T, token string, ids []string) {
	t.Helper()
	for _, id := range ids {
		if res := a.inviteID(token, id); res.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d %s", res.Code, res.Body)
		}
	}
}

// M5-02, AC-1 and AC-5
func TestACandidateAndTheRepresentativesShareTheDailyLimit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	mother := a.represent(t, "Nadia", "Ali", "assistant", "send_invitations")
	women := a.women(t, 11)
	a.setLimit(t, "10")
	a.inviteAll(t, farhan, women[:6])
	a.inviteAll(t, mother, women[6:10])
	var told []string
	for i := range 10 {
		told = append(told, "woman"+strconv.Itoa(i+1)+"@example.com"+newInvitation)
	}

	for _, token := range []string{ali, farhan, mother} {
		expect(t, a.inviteID(token, women[10]), http.StatusTooManyRequests, noneLeft)
	}
	a.sent.Expect(t, told...)         // and not the eleventh
	a.inviteAll(t, bilal, women[10:]) // someone else has a limit of their own

	a.setLimit(t, "11") // counts from the next request
	a.inviteAll(t, ali, women[10:])
	expect(t, a.inviteID(ali, a.id(t, "Woman11")), http.StatusConflict, alreadySent)
}

// expectLeft checks how many invitations can still be sent today.
func (a *app) expectLeft(t *testing.T, token string, want int) {
	t.Helper()
	res := a.send("GET", sentURL, token, "")
	var list struct{ LeftToday *int }
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || list.LeftToday == nil || *list.LeftToday != want {
		t.Errorf("expected %d left today, got %d %s", want, res.Code, res.Body)
	}
}

// M5-02, AC-2
func TestTheLimitStartsAgainAtMidnightInPakistan(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	women := a.women(t, 2)
	a.setLimit(t, "1")
	a.inviteAll(t, ali, women[:1])
	// The day in Pakistan ends at 19:00 in UTC.
	a.exec(t, "UPDATE invitations SET created_at = '2027-01-10T18:59:59Z'")
	a.now = time.Date(2027, 1, 10, 18, 59, 59, 0, time.UTC)
	a.expectLeft(t, ali, 0)
	expect(t, a.inviteID(ali, women[1]), http.StatusTooManyRequests, noneLeft)

	a.now = a.now.Add(time.Second)
	a.expectLeft(t, ali, 1)
	a.exec(t, "UPDATE invitations SET created_at = '2027-01-10T19:00:00Z'")
	a.expectLeft(t, ali, 0) // the first moment belongs to the new day
	a.exec(t, "UPDATE invitations SET created_at = '2027-01-10T18:59:59Z'")
	a.inviteAll(t, ali, women[1:])
}

// M5-02, AC-3, AC-7 and AC-8
func TestTheSentListSaysHowManyAreLeftToday(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	women := a.women(t, 2)
	a.expectLeft(t, ali, 30)
	a.setLimit(t, "3")
	a.inviteAll(t, ali, women[:1])
	a.expectLeft(t, ali, 2)

	expect(t, a.inviteID(ali, women[0]), http.StatusConflict, alreadySent)
	expect(t, a.inviteID(ali, nobody), http.StatusNotFound, notAvailable)
	a.expectLeft(t, ali, 2) // a refused one doesn't count

	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now()")
	a.expectLeft(t, ali, 2) // a withdrawn one does
	a.invite(t, hafsa, "Ali")
	a.expectLeft(t, ali, 2) // a received one is not his
	a.inviteAll(t, farhan, women[1:])
	a.expectLeft(t, ali, 1)
	a.expectLeft(t, farhan, 1)

	a.setLimit(t, "1") // lower than what he sent already
	a.expectLeft(t, ali, 0)
}

// M5-02, AC-4
func TestTheLastInvitationOfTheDayIsSentOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	women := a.women(t, 2)
	a.setLimit(t, "1")
	for range 5 { // the requests must overlap, so one try could miss a mistake
		var group sync.WaitGroup
		statuses := make([]int, 2)
		for i, token := range []string{ali, farhan} {
			group.Go(func() { statuses[i] = a.inviteID(token, women[i]).Code })
		}
		group.Wait()
		slices.Sort(statuses)
		if !slices.Equal(statuses, []int{http.StatusCreated, http.StatusTooManyRequests}) {
			t.Fatalf("expected one invitation and one refusal, got %v", statuses)
		}
		a.exec(t, "TRUNCATE invitations CASCADE")
	}
}

// AC-2, AC-3 and AC-4
func TestTheSettingOfTheRecipientDecidesWhoMayInvite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.change(t, "Ali", "smoking = 'occasionally'")
	prefer := func(name, level string) {
		a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values)
			SELECT id, 'smoking', $2, '{never}' FROM candidates WHERE first_name = $1`, name, level)
	}
	prefer("Hafsa", "mandatory")
	prefer("Sara", "preferred") // only Mandatory counts

	hafsa := a.id(t, "Hafsa")
	a.expectCanInvite(t, ali, "Hafsa", false)
	expect(t, a.inviteID(ali, hafsa), http.StatusConflict, notAllowed)
	a.exec(t, "INSERT INTO field_visibility SELECT id, 'smoking', 'only_me' FROM candidates WHERE first_name = 'Ali'")
	expect(t, a.inviteID(ali, hafsa), http.StatusConflict, notAllowed) // a hidden answer counts too (DEC-201)
	a.expectList(t, sentURL, ali)
	a.sent.Expect(t)

	a.change(t, "Hafsa", "who_can_invite = 'anyone_verified'")
	a.expectCanInvite(t, ali, "Hafsa", true)
	a.invite(t, ali, "Hafsa")
	a.change(t, "Hafsa", "who_can_invite = 'meets_mandatory'")
	a.expectList(t, sentURL, ali, "Hafsa pending") // it only counts when sending
	a.expectCanInvite(t, ali, "Hafsa", false)      // sent already

	// She fails his own Mandatory preference, because she never answered.
	prefer("Ali", "mandatory")
	a.expectCanInvite(t, ali, "Sara", true)
	a.invite(t, ali, "Sara")
}

// AC-5
func TestOnlyVerifiedUsersInvite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	hafsa := a.id(t, "Hafsa")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	expectAll := func(token string, status int, body string) {
		t.Helper()
		expect(t, a.inviteID(token, hafsa), status, body)
		expect(t, a.send("GET", sentURL, token, ""), status, body)
		expect(t, a.send("GET", receivedURL, token, ""), status, body)
	}
	expectAll("", http.StatusUnauthorized, logInAgain)
	expectAll(a.signUp(t, "New", "candidate"), http.StatusConflict, noProfile)
	a.exec(t, "UPDATE representatives SET verification_status = 'pending'")
	expectAll(farhan, http.StatusForbidden, verifyFirst)
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.change(t, "Ali", "verification_status = 'pending'")
	expectAll(farhan, http.StatusForbidden, heMustVerify)
	expectAll(ali, http.StatusForbidden, verifyFirst)
	a.change(t, "Ali", "verification_status = 'verified'")
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expectAll(wali, http.StatusForbidden, noPermission)
	assistant := a.represent(t, "Nadia", "Ali", "assistant", "browse", "shortlist")
	expectAll(assistant, http.StatusForbidden, noPermission)
}

// AC-6
func TestBothSidesSeeWhichRepresentativeInvited(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	if sent := a.invite(t, farhan, "Hafsa").text(); sent != "Hafsa pending by Farhan Ahmed, brother" {
		t.Errorf("expected an invitation by Farhan, got %q", sent)
	}
	a.sent.Expect(t, "hafsa@example.com"+newInvitation)
	expectBoth := func() {
		t.Helper()
		a.expectList(t, sentURL, ali, "Hafsa pending by Farhan Ahmed, brother")
		a.expectList(t, receivedURL, hafsa, "Ali pending by Farhan, brother")
		if body := a.send("GET", receivedURL, hafsa, "").Body.String(); strings.Contains(body, "Ahmed") {
			t.Errorf("the surname of the representative must stay hidden, got %s", body)
		}
	}
	expectBoth()
	a.expectList(t, sentURL, farhan, "Hafsa pending by Farhan Ahmed, brother")
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	expectBoth() // also after his access ended
}

// AC-7
func TestOnlyALiveProfileInvites(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	hafsa := a.id(t, "Hafsa")
	for _, c := range []struct{ gone, back string }{
		{"approval_status = 'pending'", "approval_status = 'approved'"},
		{"profile_visibility = 'hidden'", "profile_visibility = 'discoverable'"},
		{"profile_visibility = 'found_match'", "profile_visibility = 'discoverable'"},
	} {
		a.change(t, "Ali", c.gone)
		expect(t, a.inviteID(ali, hafsa), http.StatusConflict, notLive)
		a.expectCanInvite(t, ali, "Hafsa", false)
		a.change(t, "Ali", c.back)
	}
	a.expectCanInvite(t, ali, "Hafsa", true)
	a.invite(t, ali, "Hafsa")
}

func TestWhoIsNotAvailableCanNotBeInvited(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Bilal", "male")
	a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Sara", "female")
	a.change(t, "Sara", "profile_visibility = 'hidden'")
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT hers.id, his.id, 'blocked', hers.account_id FROM candidates AS hers, candidates AS his
		WHERE hers.first_name = 'Hafsa' AND his.first_name = 'Ali'`)
	for _, id := range []string{a.id(t, "Hafsa"), a.id(t, "Sara"), a.id(t, "Bilal"), a.id(t, "Ali"), nobody, "not-an-id"} {
		expect(t, a.inviteID(ali, id), http.StatusNotFound, notAvailable)
	}
	expect(t, a.send("POST", sendURL, ali, `{}`), http.StatusNotFound, notAvailable)
	a.sent.Expect(t)
}

// AC-8
func TestOnlyOneInvitationIsPendingBetweenTwoPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	first := a.invite(t, ali, "Hafsa")
	expect(t, a.inviteID(ali, a.id(t, "Hafsa")), http.StatusConflict, alreadySent)
	expect(t, a.inviteID(hafsa, a.id(t, "Ali")), http.StatusConflict, alreadyGot)
	a.expectCanInvite(t, hafsa, "Ali", false)

	a.exec(t, "UPDATE invitations SET status = 'withdrawn', answered_at = now() WHERE id = $1", first.ID)
	a.expectList(t, sentURL, ali)
	a.expectList(t, receivedURL, hafsa)
	a.invite(t, hafsa, "Ali")
}

// AC-8
func TestInvitationsAtTheSameMomentAreOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	hisID, herID := a.id(t, "Ali"), a.id(t, "Hafsa")
	for range 5 {
		var group sync.WaitGroup
		statuses := make(chan int, 4)
		for range 2 {
			group.Go(func() { statuses <- a.inviteID(ali, herID).Code })
			group.Go(func() { statuses <- a.inviteID(hafsa, hisID).Code })
		}
		group.Wait()
		close(statuses)
		count := map[int]int{}
		for status := range statuses {
			count[status]++
		}
		if count[http.StatusCreated] != 1 || count[http.StatusConflict] != 3 {
			t.Fatalf("expected one invitation and three refusals, got %v", count)
		}
		a.exec(t, "TRUNCATE invitations CASCADE")
	}
}

// AC-9
func TestAnInvitationToSomeoneWhoIsNotAvailableSaysNoMore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Laiba", "female")
	a.candidate(t, "Sara", "female")
	a.invite(t, ali, "Hafsa")
	a.invite(t, ali, "Laiba")
	a.invite(t, ali, "Sara")
	a.exec(t, `INSERT INTO relationship_events (candidate_id, other_candidate_id, kind, account_id)
		SELECT hers.id, his.id, 'hidden_from', hers.account_id FROM candidates AS hers, candidates AS his
		WHERE hers.first_name = 'Laiba' AND his.first_name = 'Ali'`)
	a.change(t, "Hafsa", "profile_visibility = 'hidden'")
	a.expectList(t, sentURL, ali, "Sara pending", "unavailable", "unavailable")
	if body := a.send("GET", sentURL, ali, "").Body.String(); strings.Contains(body, a.id(t, "Hafsa")) || strings.Contains(body, a.id(t, "Laiba")) {
		t.Errorf("nothing may say who it was, got %s", body)
	}
	a.change(t, "Hafsa", "profile_visibility = 'discoverable'")
	a.expectList(t, sentURL, ali, "Sara pending", "unavailable", "Hafsa pending")

	// The other way round, the invitation leaves her list and comes back.
	a.change(t, "Ali", "profile_visibility = 'hidden'")
	a.expectList(t, receivedURL, hafsa)
	a.change(t, "Ali", "profile_visibility = 'discoverable'")
	a.expectList(t, receivedURL, hafsa, "Ali pending")
}

func TestEveryInvitationIsOnExactlyOnePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	// Sent at the same moment, so only a fixed order keeps the pages apart.
	a.exec(t, `INSERT INTO accounts (email) SELECT 'woman' || n || '@example.com' FROM generate_series(1, 25) AS n`)
	a.exec(t, `INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, email, 'female', '2000-01-01', 'verified', 'approved' FROM accounts WHERE email LIKE 'woman%'`)
	pair := `SELECT his.id, hers.id, his.account_id FROM candidates AS his, candidates AS hers
		WHERE his.first_name = 'Ali' AND hers.gender = 'female'`
	for _, c := range []struct{ url, insert string }{
		{sentURL, "INSERT INTO invitations (sender_id, recipient_id, account_id) "},
		{receivedURL, "INSERT INTO invitations (recipient_id, sender_id, account_id) "},
	} {
		a.exec(t, "TRUNCATE invitations CASCADE")
		a.exec(t, c.insert+pair)
		seen := map[string]bool{}
		for page, size := range []int{20, 5, 0} {
			var list struct {
				Data []invitation
				Meta struct{ Page, Total int }
			}
			res := a.send("GET", c.url+"?page="+string(rune('1'+page)), ali, "")
			if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || list.Data == nil || len(list.Data) != size ||
				list.Meta.Total != 25 || list.Meta.Page != page+1 {
				t.Errorf("%s page %d: expected %d of 25, got %d %+v", c.url, page+1, size, len(list.Data), list.Meta)
			}
			for _, one := range list.Data {
				seen[one.ID] = true
			}
		}
		if len(seen) != 25 {
			t.Errorf("%s: expected every invitation on exactly one page, got %d", c.url, len(seen))
		}
		if res := a.send("GET", c.url+"?page=0", ali, ""); res.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for page 0, got %d", res.Code)
		}
	}
}

func TestNothingIsSentWhileThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.exec(t, "INSERT INTO photos (id, candidate_id, position) SELECT gen_random_uuid(), id, 1 FROM candidates WHERE first_name = 'Hafsa'")
	expect(t, a.inviteID(ali, a.id(t, "Hafsa")), http.StatusServiceUnavailable, photosOff)
	a.expectList(t, sentURL, ali) // so the user can try again
	a.sent.Expect(t)
}
