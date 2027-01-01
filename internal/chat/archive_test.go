package chat_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

const archivedURL = chatsURL + "?archived=true"

// archive puts a chat away, or takes it out again.
func (a *app) archive(t *testing.T, token, chatID string, away bool) {
	t.Helper()
	method := "DELETE"
	if away {
		method = "PUT"
	}
	expect(t, a.send(method, chatsURL+"/"+chatID+"/archive", token, ""), http.StatusNoContent, "")
}

// expectInbox checks the names in the inbox of someone, and those under "Archived". Each chat
// must also say where it is, in the list and when it is read alone.
func (a *app) expectInbox(t *testing.T, token string, inbox, archived []string) {
	t.Helper()
	for _, c := range []struct {
		url      string
		archived bool
		want     []string
	}{{chatsURL, false, inbox}, {archivedURL, true, archived}} {
		var list struct {
			Data []chatAnswer
			Meta struct{ Total int }
		}
		read(t, a.send("GET", c.url, token, ""), http.StatusOK, &list)
		var got []string
		for _, one := range list.Data {
			got = append(got, one.Name)
			if alone := a.readChat(t, token, one.ID); one.Archived != c.archived || alone.Archived != c.archived {
				t.Errorf("expected archived to be %t, got %t in the list and %t alone", c.archived, one.Archived, alone.Archived)
			}
		}
		if list.Data == nil || !slices.Equal(got, c.want) || list.Meta.Total != len(c.want) {
			t.Errorf("%s: expected %q, got %q and a total of %d", c.url, c.want, got, list.Meta.Total)
		}
	}
}

// AC-1 (AC-CHT-010)
func TestAnArchivedChatLeavesOnlyTheOwnInbox(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.connect(t, ali, sara, "Sara")
	a.writeWell(t, hafsa, id, 1, "Salam")
	a.expectInbox(t, ali, []string{"Hafsa", "Sara"}, nil) // now her message is delivered
	hers := open(t, a.serve(t), hafsa)
	var before, after json.RawMessage
	read(t, a.send("GET", chatsURL, hafsa, ""), http.StatusOK, &before)

	a.archive(t, ali, id, true)
	a.expectInbox(t, ali, []string{"Sara"}, []string{"Hafsa"})
	a.expectInbox(t, hafsa, []string{"Ali"}, nil)
	a.expectMessages(t, ali, id, "Salam")
	a.expectUnread(t, ali, id, 1)

	// She is not told, and sees the same as before.
	hers.expectNoEvent(t)
	read(t, a.send("GET", chatsURL, hafsa, ""), http.StatusOK, &after)
	if string(after) != string(before) {
		t.Errorf("expected her chats to stay the same, got %s after %s", after, before)
	}
}

// AC-2
func TestAChatTakenOutOfTheArchiveIsBackInItsPlace(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.connect(t, ali, sara, "Sara") // newer, so above Hafsa

	a.archive(t, ali, id, false) // it was never archived
	a.archive(t, ali, id, true)
	a.archive(t, ali, id, false)
	a.archive(t, ali, id, false)
	a.expectInbox(t, ali, []string{"Sara", "Hafsa"}, nil)
}

// AC-3
func TestANewMessageBringsAnArchivedChatBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	withSara := a.connect(t, ali, sara, "Sara").ChatID
	a.archive(t, ali, withSara, true) // another chat stays where it is
	for number, sender := range []string{hafsa, ali} {
		a.archive(t, ali, id, true)
		a.archive(t, hafsa, id, true)
		a.writeWell(t, sender, id, number+1, "Salam")
		a.expectInbox(t, ali, []string{"Hafsa"}, []string{"Sara"})
		a.expectInbox(t, hafsa, []string{"Ali"}, nil)
	}

	// An edit is not a new message, and neither is a second try of the app.
	a.archive(t, hafsa, id, true)
	a.editWell(t, ali, id, 2, "Salam again")
	var same message
	read(t, a.write(ali, id, messageID(2), "Salam"), http.StatusOK, &same)
	a.expectInbox(t, hafsa, nil, []string{"Ali"})
}

// AC-4, also for a wali
func TestARepresentativeHasTheirOwnArchive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "browse", "send_messages", "read_conversations")
	usman := a.represent(t, "Usman", "Ali", "wali", "read_conversations")

	a.archive(t, farhan, id, true)
	a.expectInbox(t, farhan, nil, []string{"Hafsa"})
	a.expectInbox(t, ali, []string{"Hafsa"}, nil)
	a.expectInbox(t, usman, []string{"Hafsa"}, nil)

	a.archive(t, farhan, id, false)
	a.archive(t, ali, id, true)
	a.archive(t, usman, id, true)
	a.expectInbox(t, farhan, []string{"Hafsa"}, nil)
	a.expectInbox(t, ali, nil, []string{"Hafsa"})
	a.expectInbox(t, usman, nil, []string{"Hafsa"})

	a.writeWell(t, hafsa, id, 1, "Salam") // brings it back for everyone
	a.expectInbox(t, ali, []string{"Hafsa"}, nil)
	a.expectInbox(t, usman, []string{"Hafsa"}, nil)
}

// AC-5 and AC-6
func TestAnEndedChatCanBeArchivedTwice(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	a.end(t, hafsa, with)
	archivedAt := func() string { return a.query(t, "SELECT archived_at::text FROM chat_members") }
	a.archive(t, ali, with.ChatID, true)
	first := archivedAt()
	a.archive(t, ali, with.ChatID, true)
	if second := archivedAt(); second != first {
		t.Errorf("expected the first time %s to stay, got %s", first, second)
	}
	a.expectInbox(t, ali, nil, []string{"Hafsa"})
	a.expectInbox(t, hafsa, []string{"Ali"}, nil)
}

func TestWhoCanArchiveAChat(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	sana := a.represent(t, "Sana", "Ali", "assistant", "browse")
	newcomer := a.signUp(t, "New", "candidate")
	for _, c := range []struct {
		token, chat string
		status      int
		body        string
	}{
		{bilal, id, http.StatusNotFound, chatNotFound},
		{ali, nobody, http.StatusNotFound, chatNotFound},
		{ali, "not-an-id", http.StatusNotFound, chatNotFound},
		{"", id, http.StatusUnauthorized, logInAgain},
		{sana, id, http.StatusForbidden, noPermission},
		{newcomer, id, http.StatusConflict, noProfile},
	} {
		for _, method := range []string{"PUT", "DELETE"} {
			expect(t, a.send(method, chatsURL+"/"+c.chat+"/archive", c.token, ""), c.status, c.body)
		}
	}
	a.expectInbox(t, ali, []string{"Hafsa"}, nil)
}

func TestTheArchivedFilterIsTrueOrFalse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	if res := a.send("GET", chatsURL+"?archived=false", ali, ""); res.Code != http.StatusOK {
		t.Errorf("expected 200, got %d %s", res.Code, res.Body)
	}
	expect(t, a.send("GET", chatsURL+"?archived=maybe", ali, ""), http.StatusBadRequest, fieldRefusal("archived", "Please choose true or false."))
}
