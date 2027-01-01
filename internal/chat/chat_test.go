// Go idea: a test package with the ending _test only sees what the package exports. It is
// needed here, because these tests also use invitations, which itself uses chat.
package chat_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/admin"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/invitations"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	testSecret = "fake-secret-that-is-32-characters"
	chatsURL   = "/api/v1/chats"
	nobody     = "99999999-9999-4999-8999-999999999999"
)

// refusal is the whole body of an error without fields.
func refusal(status, message string) string {
	return `{"errors":[],"message":"` + message + `","statusCode":` + status + `}`
}

// fieldRefusal is the whole body of an error about one field.
func fieldRefusal(field, message string) string {
	return `{"errors":[{"field":"` + field + `","message":"` + message + `"}],"message":"Please check the details you entered.","statusCode":400}`
}

var (
	logInAgain     = refusal("401", "Please log in again.")
	noPermission   = refusal("403", "You do not have permission to do this.")
	chatNotFound   = refusal("404", "Chat not found.")
	noSuchMessage  = refusal("404", "Message not found.")
	chatEnded      = refusal("409", "This chat has ended.")
	noProfile      = refusal("409", "There is no profile yet.")
	wrongText      = fieldRefusal("text", "Please write a message of up to 2,000 characters.")
	sendIDAgain    = fieldRefusal("id", "Please send the message again.")
	unreadableBody = refusal("400", "The request could not be read.")
)

// app is the chat part of the API with its own database.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
	live    *chat.Live
	notices testnotify.Fake
	later   time.Duration // how far the clock of the chat is ahead
	images  *testr2.Fake  // the files of the chat images
	score   string        // what the fake image model answers. Empty: it is broken
}

func newApp(t *testing.T) *app {
	t.Helper()
	_, photos := testr2.New(t)
	files, chatImages := testr2.New(t)
	pool := testdb.New(t)
	notifier, notices := testnotify.New(t, pool)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	live := chat.NewLive(pool, chatImages)
	a := &app{pool: pool, live: live, notices: notices, images: files}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"nsfw":%s}`, a.score)
	}))
	t.Cleanup(model.Close)
	live.Now = func() time.Time { return time.Now().Add(a.later) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+chatsURL, login.ForUser(chat.List(live, photos)))
	mux.HandleFunc("GET "+chatsURL+"/{id}", login.ForUser(chat.Get(live, photos)))
	mux.HandleFunc("GET "+chatsURL+"/{id}/messages", login.ForUser(chat.ListMessages(live)))
	mux.HandleFunc("POST "+chatsURL+"/{id}/messages", login.ForUser(chat.Send(live, notifier)))
	mux.HandleFunc("PATCH "+chatsURL+"/{id}/messages/{messageId}", login.ForUser(chat.Edit(live)))
	mux.HandleFunc("PUT "+chatsURL+"/{id}/images/{messageId}", login.ForUser(chat.SendImage(live, notifier, model.URL)))
	mux.HandleFunc("POST "+chatsURL+"/{id}/read", login.ForUser(chat.Read(live)))
	mux.HandleFunc("PUT "+chatsURL+"/{id}/archive", login.ForUser(chat.SetArchived(pool, true)))
	mux.HandleFunc("DELETE "+chatsURL+"/{id}/archive", login.ForUser(chat.SetArchived(pool, false)))
	mux.HandleFunc("PUT "+chatPrivacyURL, login.ForUser(profiles.SetChatPrivacy(pool, live.PresenceSwitched)))
	mux.HandleFunc("GET "+liveURL, login.ForUserUntil(live.Open))
	mux.HandleFunc("POST /api/v1/invitations", login.ForUser(invitations.Send(notifier, photos, time.Now)))
	mux.HandleFunc("POST /api/v1/invitations/{id}/accept", login.ForUser(invitations.Accept(notifier, photos, live)))
	mux.HandleFunc("GET /api/v1/connections", login.ForUser(invitations.ListConnections(pool, photos)))
	mux.HandleFunc("POST /api/v1/connections/{id}/end", login.ForUser(invitations.EndConnection(pool, live)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/block", login.ForUser(invitations.Exclude(pool, live, invitations.Blocked)))
	mux.HandleFunc("PATCH /api/v1/profile/representatives/{id}", login.ForUser(accounts.ChangeRepresentative(notifier, live.ReadersChanged)))
	mux.HandleFunc("DELETE /api/v1/profile/representatives/{id}", login.ForUser(accounts.RemoveRepresentative(notifier, live.ReadersChanged)))
	mux.HandleFunc("POST /api/v1/profile/representatives/{id}/confirm", login.ForUser(accounts.ConfirmRepresentative(notifier, live.ReadersChanged)))
	admin.AddRoutes(mux, login, photos, storage.Bucket{}, chatImages, nil, notifier, live)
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
	a.exec(t, "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK')", email(name), accountType)
	return a.token(t, name, time.Minute)
}

// token returns an access token that works for this long.
func (a *app) token(t *testing.T, name string, valid time.Duration) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   a.query(t, "SELECT id::text FROM accounts WHERE email = $1", email(name)),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(valid)),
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

func (a *app) id(t *testing.T, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM candidates WHERE first_name = $1", name)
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

// read expects an answer with this status, and reads it into target.
func read(t *testing.T, res *httptest.ResponseRecorder, status int, target any) {
	t.Helper()
	if err := json.Unmarshal(res.Body.Bytes(), target); err != nil || res.Code != status {
		t.Fatalf("expected %d, got %d %s", status, res.Code, res.Body)
	}
}

type connection struct{ ID, ChatID string }

// connect lets one person invite another, who accepts.
func (a *app) connect(t *testing.T, sender, recipient, recipientName string) connection {
	t.Helper()
	var invitation struct{ ID string }
	read(t, a.send("POST", "/api/v1/invitations", sender, `{"candidateId":"`+a.id(t, recipientName)+`"}`), http.StatusCreated, &invitation)
	var made connection
	read(t, a.send("POST", "/api/v1/invitations/"+invitation.ID+"/accept", recipient, ""), http.StatusOK, &made)
	if made.ChatID == "" {
		t.Fatal("expected the connection to have a chat")
	}
	return made
}

func (a *app) end(t *testing.T, token string, which connection) {
	t.Helper()
	expect(t, a.send("POST", "/api/v1/connections/"+which.ID+"/end", token, ""), http.StatusNoContent, "")
}

type message struct {
	ID       string
	Mine     bool
	SentByMe bool
	SentBy   *sender
	Text     string // empty for an image
	Image    *picture
	SentAt   time.Time
	Receipt  *string

	Edited        bool
	EditableUntil *time.Time
}

// picture is the image of a message. The fields are in the order of the JSON.
type picture struct {
	URL    *string `json:"url"`
	Status string  `json:"status"`
}

// sender is the label of a message that a representative wrote.
type sender struct {
	Name         string `json:"name"`
	Relationship string `json:"relationship"`
}

// messageID returns the ID that an app could make for its message with this number.
func messageID(number int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", number) }

func (a *app) write(token, chatID, id, text string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"id": id, "text": text})
	return a.send("POST", chatsURL+"/"+chatID+"/messages", token, string(body))
}

// writeWell expects that to work.
func (a *app) writeWell(t *testing.T, token, chatID string, number int, text string) message {
	t.Helper()
	var sent message
	read(t, a.write(token, chatID, messageID(number), text), http.StatusCreated, &sent)
	return sent
}

// expectMessages checks the messages that someone reads, the newest first. Their own start with "me: ".
func (a *app) expectMessages(t *testing.T, token, chatID string, want ...string) {
	t.Helper()
	var list struct{ Data []message }
	read(t, a.send("GET", chatsURL+"/"+chatID+"/messages", token, ""), http.StatusOK, &list)
	var got []string
	for _, one := range list.Data {
		text := one.Text
		if one.Mine {
			text = "me: " + text
		}
		got = append(got, text)
	}
	if list.Data == nil || !slices.Equal(got, want) {
		t.Errorf("expected messages %q, got %q", want, got)
	}
}

type chatAnswer struct {
	ID, Status, Name string
	Candidate        *struct{ FirstName string }
	ChatReaders      []string
	CanSend          bool
	LastMessage      *message
	Unread           int
	Archived         bool
}

// text writes a chat as "Hafsa open, card, 2 unread, last: Salam".
func (c chatAnswer) text() string {
	text := c.Name + " " + c.Status
	if c.Candidate != nil {
		text += ", card"
	}
	text += fmt.Sprintf(", %d unread", c.Unread)
	if c.LastMessage != nil {
		text += ", last: " + c.LastMessage.Text
	}
	return text
}

// expectChats checks the list of chats, and that reading each one alone gives the same.
func (a *app) expectChats(t *testing.T, token string, want ...string) {
	t.Helper()
	var list struct {
		Data []chatAnswer
		Meta struct{ Page, PageSize, Total int }
	}
	read(t, a.send("GET", chatsURL, token, ""), http.StatusOK, &list)
	var got []string
	for _, one := range list.Data {
		got = append(got, one.text())
		var alone chatAnswer
		read(t, a.send("GET", chatsURL+"/"+one.ID, token, ""), http.StatusOK, &alone)
		if alone.ID != one.ID || alone.text() != one.text() {
			t.Errorf("expected the same chat as in the list, got %+v", alone)
		}
	}
	if list.Data == nil || !slices.Equal(got, want) || list.Meta.Total != len(want) || list.Meta.Page != 1 || list.Meta.PageSize != 20 {
		t.Errorf("expected chats %q, got %q and %+v", want, got, list.Meta)
	}
}

// AC-1 (AC-INV-001)
func TestConnectedPeopleHaveAChatBeforeTheFirstMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	a.expectChats(t, ali)
	withHafsa := a.connect(t, ali, hafsa, "Hafsa")
	a.connect(t, ali, sara, "Sara")
	a.expectChats(t, ali, "Sara open, card, 0 unread", "Hafsa open, card, 0 unread")
	a.expectChats(t, hafsa, "Ali open, card, 0 unread")
	a.expectMessages(t, hafsa, withHafsa.ChatID)

	// The list of connections has the same chat.
	var list struct{ Data []connection }
	read(t, a.send("GET", "/api/v1/connections", hafsa, ""), http.StatusOK, &list)
	if len(list.Data) != 1 || list.Data[0].ChatID != withHafsa.ChatID {
		t.Errorf("expected the chat %s, got %+v", withHafsa.ChatID, list.Data)
	}

	// A new message brings the chat to the top, and only the other side has it unread.
	a.writeWell(t, hafsa, withHafsa.ChatID, 1, "Salam")
	a.expectChats(t, ali, "Hafsa open, card, 1 unread, last: Salam", "Sara open, card, 0 unread")
	a.expectChats(t, hafsa, "Ali open, card, 0 unread, last: Salam")
}

// AC-3 (NFR-013)
func TestMessagesAreReadLaterInTheRightOrder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	sent := a.writeWell(t, ali, id, 1, " Salam,\r\nHafsa \n")
	if sent.ID != messageID(1) || !sent.Mine || sent.Text != "Salam,\nHafsa" || time.Since(sent.SentAt).Abs() > time.Minute {
		t.Errorf("expected the message, got %+v", sent)
	}
	a.writeWell(t, hafsa, id, 2, "وعلیکم السلام")
	a.expectMessages(t, ali, id, "وعلیکم السلام", "me: Salam,\nHafsa")
	a.expectMessages(t, hafsa, id, "me: وعلیکم السلام", "Salam,\nHafsa")

	// Older ones come 50 at a time.
	a.later = time.Hour // the limit of 30 in a minute is not for this test
	for number := 3; number <= 52; number++ {
		a.writeWell(t, ali, id, number, fmt.Sprint(number))
	}
	var page struct{ Data []message }
	read(t, a.send("GET", chatsURL+"/"+id+"/messages", hafsa, ""), http.StatusOK, &page)
	if len(page.Data) != 50 || page.Data[0].Text != "52" || page.Data[49].Text != "3" {
		t.Fatalf("expected the messages 52 to 3, got %+v", page.Data)
	}
	read(t, a.send("GET", chatsURL+"/"+id+"/messages?before="+page.Data[49].ID, hafsa, ""), http.StatusOK, &page)
	if len(page.Data) != 2 || page.Data[0].ID != messageID(2) || page.Data[1].ID != messageID(1) {
		t.Errorf("expected the messages 2 and 1, got %+v", page.Data)
	}
	for _, wrong := range []string{nobody, "not-an-id"} {
		expect(t, a.send("GET", chatsURL+"/"+id+"/messages?before="+wrong, hafsa, ""), http.StatusNotFound, noSuchMessage)
	}
}

// AC-4
func TestTheSameMessageIsSavedOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	withSara := a.connect(t, ali, sara, "Sara").ChatID

	// Ten at the same moment: one is new, and the others were saved before.
	var group sync.WaitGroup
	answers := make(chan *httptest.ResponseRecorder, 10)
	for range 10 {
		group.Go(func() { answers <- a.write(ali, with.ChatID, messageID(1), "Salam") })
	}
	group.Wait()
	close(answers)
	var codes []int
	bodies := map[string]bool{}
	for res := range answers {
		codes = append(codes, res.Code)
		bodies[res.Body.String()] = true
	}
	slices.Sort(codes)
	if want := []int{200, 200, 200, 200, 200, 200, 200, 200, 200, 201}; !slices.Equal(codes, want) || len(bodies) != 1 {
		t.Errorf("expected %v with the same message, got %v %v", want, codes, bodies)
	}
	a.expectMessages(t, hafsa, with.ChatID, "Salam")

	// The ID is taken for another text, another chat and another sender.
	expect(t, a.write(ali, with.ChatID, messageID(1), "Something else"), http.StatusBadRequest, sendIDAgain)
	expect(t, a.write(ali, withSara, messageID(1), "Salam"), http.StatusBadRequest, sendIDAgain)
	expect(t, a.write(hafsa, with.ChatID, messageID(1), "Salam"), http.StatusBadRequest, sendIDAgain)
	for _, wrong := range []string{"", "not-an-id"} {
		expect(t, a.write(ali, with.ChatID, wrong, "Salam"), http.StatusBadRequest, sendIDAgain)
	}
	a.expectMessages(t, sara, withSara)

	// The app learns that it was saved, also when the chat ended since then.
	a.end(t, hafsa, with)
	if res := a.write(ali, with.ChatID, messageID(1), "Salam"); res.Code != http.StatusOK {
		t.Errorf("expected 200, got %d %s", res.Code, res.Body)
	}
}

// AC-5
func TestAMessageHasUpTo2000Characters(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	for _, wrong := range []string{"", " \n\t ", strings.Repeat("م", 2001)} {
		expect(t, a.write(ali, id, messageID(1), wrong), http.StatusBadRequest, wrongText)
	}
	expect(t, a.send("POST", chatsURL+"/"+id+"/messages", ali, "{"), http.StatusBadRequest, unreadableBody)
	a.expectMessages(t, hafsa, id)
	a.writeWell(t, ali, id, 1, strings.Repeat("م", 2000))
}

// AC-6 (AC-INV-006) and AC-7
func TestAnEndedChatCanBeReadAndOpensAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	first := a.connect(t, ali, hafsa, "Hafsa")
	a.writeWell(t, ali, first.ChatID, 1, "Salam")

	a.end(t, hafsa, first)
	for _, token := range []string{ali, hafsa} {
		expect(t, a.write(token, first.ChatID, messageID(2), "Hello?"), http.StatusConflict, chatEnded)
	}
	a.expectMessages(t, ali, first.ChatID, "me: Salam")
	a.expectMessages(t, hafsa, first.ChatID, "Salam")
	a.expectChats(t, ali, "Hafsa ended, 0 unread, last: Salam")
	a.expectChats(t, hafsa, "Ali ended, card, 1 unread, last: Salam") // she still finds him (DEC-057)

	// Hafsa, who ended it, invites him again.
	again := a.connect(t, hafsa, ali, "Ali")
	if again.ChatID != first.ChatID || again.ID == first.ID {
		t.Errorf("expected a new connection with the same chat, got %+v after %+v", again, first)
	}
	a.writeWell(t, hafsa, again.ChatID, 2, "Salam again")
	a.expectMessages(t, ali, first.ChatID, "Salam again", "me: Salam")
	a.expectChats(t, ali, "Hafsa open, card, 1 unread, last: Salam again")

	// A block ends it in the same way, and looks the same to both.
	expect(t, a.send("PUT", "/api/v1/candidates/"+a.id(t, "Ali")+"/block", hafsa, ""), http.StatusNoContent, "")
	for _, token := range []string{ali, hafsa} {
		expect(t, a.write(token, first.ChatID, messageID(3), "Hello?"), http.StatusConflict, chatEnded)
	}
	a.expectChats(t, ali, "Hafsa ended, 1 unread, last: Salam again")
	a.expectChats(t, hafsa, "Ali ended, 1 unread, last: Salam again")
}

// AC-6: a message and the end of the connection wait for each other.
func TestNoMessageIsSavedAfterTheEnd(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")

	// This transaction ends the connection, but is not finished yet.
	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	for _, sql := range []string{"SELECT 1 FROM chats FOR NO KEY UPDATE", "UPDATE connections SET ended_at = now()"} {
		if _, err := tx.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	answer := make(chan *httptest.ResponseRecorder, 1)
	go func() { answer <- a.write(ali, with.ChatID, messageID(1), "Salam") }()
	select {
	case res := <-answer:
		t.Fatalf("expected the message to wait, got %d %s", res.Code, res.Body)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect(t, <-answer, http.StatusConflict, chatEnded)
	a.expectMessages(t, hafsa, with.ChatID)
}

// AC-6, the other way round: whoever ends the connection waits for a message.
func TestEndingWaitsForAMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), "SELECT 1 FROM chats FOR NO KEY UPDATE"); err != nil { // as a message does
		t.Fatal(err)
	}
	answer := make(chan *httptest.ResponseRecorder, 1)
	go func() { answer <- a.send("POST", "/api/v1/connections/"+with.ID+"/end", hafsa, "") }()
	select {
	case res := <-answer:
		t.Fatalf("expected the end to wait, got %d %s", res.Code, res.Body)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	expect(t, <-answer, http.StatusNoContent, "")
}

// AC-8
func TestWhoIsNotVerifiedReadsButDoesNotSend(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, hafsa, id, 1, "Salam")
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")

	expect(t, a.write(ali, id, messageID(2), "Salam"), http.StatusForbidden, refusal("403", "Please verify your identity first."))
	a.expectMessages(t, ali, id, "Salam")
	a.expectChats(t, ali, "Hafsa open, 1 unread, last: Salam") // without her card, which needs verification
}

// AC-9
func TestOnlyTheTwoCandidatesUseTheirChat(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "Salam")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")
	newcomer := a.signUp(t, "New", "candidate")

	a.expectChats(t, bilal)
	for _, c := range []struct {
		token, chat string
		status      int
		body        string
	}{
		{bilal, id, http.StatusNotFound, chatNotFound},
		{ali, nobody, http.StatusNotFound, chatNotFound},
		{ali, "not-an-id", http.StatusNotFound, chatNotFound},
		{"", id, http.StatusUnauthorized, logInAgain},
		{farhan, id, http.StatusForbidden, noPermission},
		{newcomer, id, http.StatusConflict, noProfile},
	} {
		expect(t, a.send("GET", chatsURL+"/"+c.chat, c.token, ""), c.status, c.body)
		expect(t, a.send("GET", chatsURL+"/"+c.chat+"/messages", c.token, ""), c.status, c.body)
		if c.token != newcomer { // who is not verified either, and hears that first or later
			expect(t, a.write(c.token, c.chat, messageID(2), "Salam"), c.status, c.body)
		}
	}
	expect(t, a.send("GET", chatsURL+"?page=0", ali, ""), http.StatusBadRequest, fieldRefusal("page", "Please enter a page number from 1."))
	a.expectMessages(t, hafsa, id, "Salam")
}
