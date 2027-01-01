package chat_test

import (
	"net/http"
	"slices"
	"testing"
)

func chatChanged(chatID string) string { return `{"chatId":"` + chatID + `","type":"chat_changed"}` }

// confirm lets the candidate give access to a representative who waits for it.
func (a *app) confirm(t *testing.T, token, name string) {
	t.Helper()
	expect(t, a.send("POST", a.linkURL(t, name)+"/confirm", token, ""), http.StatusNoContent, "")
}

// changeAccess lets the candidate change the role or the permissions of a representative.
func (a *app) changeAccess(t *testing.T, token, name, body string) {
	t.Helper()
	if res := a.send("PATCH", a.linkURL(t, name), token, body); res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
}

func (a *app) expectReaders(t *testing.T, token, chatID string, want ...string) {
	t.Helper()
	if got := a.readChat(t, token, chatID).ChatReaders; got == nil || !slices.Equal(got, want) {
		t.Errorf("expected the readers %q, got %q", want, got)
	}
}

// AC-1 (FR-CHT-050), AC-2, AC-3, AC-7 and AC-8
func TestAWaliReadsAlongWithoutWriting(t *testing.T) {
	t.Parallel()
	// Go idea: a struct without a name, for a table that is used only here.
	for _, c := range []struct{ candidate, gender, other, otherGender string }{
		{"Hafsa", "female", "Ali", "male"},
		{"Ali", "male", "Hafsa", "female"}, // a man can have a wali too
	} {
		t.Run("the wali of "+c.candidate, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			own, other := a.candidate(t, c.candidate, c.gender), a.candidate(t, c.other, c.otherGender)
			id := a.connect(t, other, own, c.candidate).ChatID
			bilal, maryam := a.candidate(t, "Bilal", "male"), a.candidate(t, "Maryam", "female")
			strange := a.connect(t, bilal, maryam, "Maryam").ChatID // a chat of two others
			a.writeWell(t, other, id, 1, "Before the wali")
			usman := a.represent(t, "Usman", c.candidate, "wali", "read_conversations")

			// He sees only this candidate's chats, also what was written before.
			a.expectChats(t, usman, c.other+" open, 1 unread, last: Before the wali")
			a.expectMessages(t, usman, id, "Before the wali")
			expect(t, a.send("GET", chatsURL+"/"+strange, usman, ""), http.StatusNotFound, chatNotFound)
			expect(t, a.send("GET", chatsURL+"/"+strange+"/messages", usman, ""), http.StatusNotFound, chatNotFound)
			var list struct{ Data []chatAnswer }
			read(t, a.send("GET", chatsURL, usman, ""), http.StatusOK, &list)
			if list.Data[0].CanSend || a.readChat(t, usman, id).CanSend {
				t.Error("expected that a wali can't send")
			}

			// New messages of both sides reach him live.
			server := a.serve(t)
			wali, others := open(t, server, usman), open(t, server, other)
			sent := a.writeWell(t, other, id, 2, "Salam")
			wali.expectEvent(t, event(t, id, sent, false))
			others.expectEvent(t, event(t, id, sent, true))
			sent = a.writeWell(t, own, id, 3, "Wa alaikum salam")
			others.expectEvent(t, event(t, id, sent, false))
			sent.SentByMe, sent.Receipt = false, new("sent")
			wali.expectEvent(t, messageEvent(t, id, sent))
			wali.expectEvent(t, receiptsEvent(id, 3, "delivered"))

			// He can't write, edit or show that he types.
			expect(t, a.write(usman, id, messageID(4), "Salam"), http.StatusForbidden, noPermission)
			expect(t, a.edit(usman, id, 3, "Changed"), http.StatusForbidden, noPermission)
			wali.typeInVain(t, id)
			others.expectNoEvent(t)
			a.expectMessages(t, own, id, "me: Wa alaikum salam", "Salam", "Before the wali")
			// That was the candidate, so the messages are delivered now. Not read.
			others.expectEvent(t, receiptsEvent(id, 2, "delivered"))

			// Nobody sees that he read it or that he is online.
			a.open(t, usman, id, 3)
			others.expectNoEvent(t)
			others.expectNoPresence(t)
			a.expectReceipts(t, other, id, "none", "delivered", "delivered")
			a.expectPresence(t, other, id, "never seen")

			// His own inbox can be put away.
			a.archive(t, usman, id, true)
			a.expectInbox(t, usman, nil, []string{c.other})
			a.expectInbox(t, own, []string{c.other}, nil)
		})
	}
}

// AC-4 (FR-CHT-051): also in the chats that they had before.
func TestTheOtherSideSeesANewWaliAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, id := a.connected(t)
	bilal := a.candidate(t, "Bilal", "male")
	second := a.connect(t, bilal, hafsa, "Hafsa")
	a.end(t, hafsa, second) // an ended chat can still be read, so it says it too
	a.notices.Expect(t, phoneOf("Hafsa")+": You have a new invitation.", email("Bilal")+": An invitation was accepted.")
	a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	a.exec(t, "UPDATE representative_links SET status = 'waiting'")
	a.expectReaders(t, ali, id)
	server := a.serve(t)
	his, hers, bilals := open(t, server, ali), open(t, server, hafsa), open(t, server, bilal)

	a.confirm(t, hafsa, "Usman")
	his.expectEvent(t, chatChanged(id))
	bilals.expectEvent(t, chatChanged(second.ChatID))
	a.expectReaders(t, ali, id, "wali")
	a.expectReaders(t, bilal, second.ChatID, "wali")
	hers.expectNoEvent(t) // about her own side nothing is shown to her
	a.notices.Expect(t)
}

// AC-5 (DEC-049)
func TestAWaliWithoutAnIDReadsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "Salam")
	usman := a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	a.exec(t, "UPDATE representatives SET verification_status = 'not_submitted'")
	wali := open(t, a.serve(t), usman)

	yourself := refusal("403", "Please verify your identity first.")
	for _, url := range []string{chatsURL, chatsURL + "/" + id, chatsURL + "/" + id + "/messages"} {
		expect(t, a.send("GET", url, usman, ""), http.StatusForbidden, yourself)
	}
	expect(t, a.markRead(usman, id, messageID(1)), http.StatusForbidden, yourself)
	expect(t, a.write(usman, id, messageID(2), "Salam"), http.StatusForbidden, yourself)
	expect(t, a.send("PUT", chatsURL+"/"+id+"/archive", usman, ""), http.StatusForbidden, yourself)
	a.writeWell(t, ali, id, 3, "Not for Usman")
	wali.expectNoEvent(t)
	a.expectReaders(t, ali, id, "wali") // as before an invitation (M5-04)
}

// AC-6
func TestAWaliWhoLosesTheRoleReadsNothingMore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, method, body string
		status             int
		answer             string // to Usman's next request
	}{
		{"another role", "PATCH", `{"role":"assistant"}`, http.StatusForbidden, noPermission},
		{"removed", "DELETE", "", http.StatusConflict, noProfile},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
			id := a.connect(t, ali, hafsa, "Hafsa").ChatID
			usman := a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
			a.expectReaders(t, ali, id, "wali")
			server := a.serve(t)
			his, wali := open(t, server, ali), open(t, server, usman)

			if res := a.send(c.method, a.linkURL(t, "Usman"), hafsa, c.body); res.Code >= 300 {
				t.Fatalf("expected it to work, got %d %s", res.Code, res.Body)
			}
			his.expectEvent(t, chatChanged(id))
			a.expectReaders(t, ali, id)
			a.writeWell(t, hafsa, id, 1, "Not for Usman")
			wali.expectNoEvent(t)
			for _, url := range []string{chatsURL, chatsURL + "/" + id, chatsURL + "/" + id + "/messages"} {
				expect(t, a.send("GET", url, usman, ""), c.status, c.answer)
			}
		})
	}
}

// The event comes only when the line about who reads along can change.
func TestTheOtherSideHearsOnlyAboutReaders(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	for _, name := range []string{"Farhan", "Sana"} {
		a.represent(t, name, "Hafsa", "assistant", "browse")
	}
	a.exec(t, "UPDATE representative_links SET status = 'waiting'")
	his := open(t, a.serve(t), ali)

	a.confirm(t, hafsa, "Farhan")                       // can't read the chats
	a.changeAccess(t, hafsa, "Sana", `{"role":"wali"}`) // only waits
	expect(t, a.send("DELETE", a.linkURL(t, "Sana"), hafsa, ""), http.StatusNoContent, "")
	a.changeAccess(t, hafsa, "Farhan", `{"permissions":["shortlist"]}`)
	his.expectNoEvent(t)

	a.changeAccess(t, hafsa, "Farhan", `{"role":"full_manager"}`)
	his.expectEvent(t, chatChanged(id))
	a.expectReaders(t, ali, id, "representative")
	a.changeAccess(t, hafsa, "Farhan", `{"permissions":["read_conversations"]}`) // still reads
	his.expectNoEvent(t)
	a.changeAccess(t, hafsa, "Farhan", `{"role":"wali"}`)
	his.expectEvent(t, chatChanged(id))
	a.expectReaders(t, ali, id, "wali")
}
