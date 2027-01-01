package chat_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// represent signs up a verified representative with the surname Ahmed, who is the brother of
// this candidate and may do this.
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

// linkURL is the address where the candidate changes or removes this representative.
func (a *app) linkURL(t *testing.T, name string) string {
	t.Helper()
	return "/api/v1/profile/representatives/" + a.query(t, `SELECT links.id::text FROM representative_links AS links
		JOIN accounts ON accounts.id = links.account_id WHERE accounts.email = $1`, email(name))
}

func (a *app) readMessages(t *testing.T, token, chatID string) []message {
	t.Helper()
	var list struct{ Data []message }
	read(t, a.send("GET", chatsURL+"/"+chatID+"/messages", token, ""), http.StatusOK, &list)
	return list.Data
}

func (a *app) readChat(t *testing.T, token, chatID string) chatAnswer {
	t.Helper()
	var one chatAnswer
	read(t, a.send("GET", chatsURL+"/"+chatID, token, ""), http.StatusOK, &one)
	return one
}

// label writes who sent a message, as one user sees it: "mine, by me, Farhan Ahmed (brother)".
func (m message) label() string {
	text := "theirs"
	if m.Mine {
		text = "mine"
	}
	if m.SentByMe {
		text += ", by me"
	}
	if m.SentBy != nil {
		text += fmt.Sprintf(", %s (%s)", m.SentBy.Name, m.SentBy.Relationship)
	}
	return text
}

// AC-1 (AC-ROL-002), AC-2, AC-3, AC-4 and AC-8
func TestEveryMessageShowsItsRealSender(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.writeWell(t, ali, id, 1, "From Ali") // before Farhan had access
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "browse", "send_messages", "read_conversations")

	// The app can't choose the sender, whatever it sends.
	body, _ := json.Marshal(map[string]any{
		"id": messageID(2), "text": "From Farhan", "sentBy": nil, "accountId": a.query(t, "SELECT id::text FROM accounts WHERE email = $1", email("Ali")),
	})
	var sent message
	read(t, a.send("POST", chatsURL+"/"+id+"/messages", farhan, string(body)), http.StatusCreated, &sent)
	if got := sent.label(); got != "mine, by me, Farhan Ahmed (brother)" {
		t.Errorf("expected Farhan's own message, got %q", got)
	}
	a.writeWell(t, hafsa, id, 3, "From Hafsa")

	for _, c := range []struct {
		name, token string
		want        []string // the newest first: Hafsa, Farhan, Ali
	}{
		{"Hafsa", hafsa, []string{"mine, by me", "theirs, Farhan (brother)", "theirs"}},
		{"Ali", ali, []string{"theirs", "mine, Farhan Ahmed (brother)", "mine, by me"}},
		{"Farhan", farhan, []string{"theirs", "mine, by me, Farhan Ahmed (brother)", "mine"}},
	} {
		var got []string
		for _, one := range a.readMessages(t, c.token, id) {
			got = append(got, one.label())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: expected %q, got %q", c.name, c.want, got)
		}
	}
	a.expectChats(t, farhan, "Hafsa open, card, 1 unread, last: From Hafsa")

	// The last message of a chat has the same label, and so has a second try of the app.
	a.writeWell(t, farhan, id, 4, "Again")
	if got := a.readChat(t, hafsa, id).LastMessage.label(); got != "theirs, Farhan (brother)" {
		t.Errorf("expected Farhan's label, got %q", got)
	}
	read(t, a.write(farhan, id, messageID(4), "Again"), http.StatusOK, &sent)
	if got := sent.label(); got != "mine, by me, Farhan Ahmed (brother)" {
		t.Errorf("expected the same label, got %q", got)
	}
	expect(t, a.write(ali, id, messageID(4), "Again"), http.StatusBadRequest, sendIDAgain)
}

// AC-5 (DEC-049) and AC-6: who may read and send.
func TestWhatARepresentativeMayDoInAChat(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	id := with.ChatID
	a.writeWell(t, hafsa, id, 1, "Salam")
	full := a.represent(t, "Farhan", "Ali", "full_manager", "browse", "send_messages", "read_conversations")
	reader := a.represent(t, "Omar", "Ali", "full_manager", "read_conversations")
	assistant := a.represent(t, "Sana", "Ali", "assistant", "browse", "shortlist")
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	alone := a.signUp(t, "Zaid", "representative") // manages nobody

	number := 1
	check := func(when, token string, reads, sends int, readBody, sendBody string) {
		t.Helper()
		number++
		for _, url := range []string{chatsURL, chatsURL + "/" + id, chatsURL + "/" + id + "/messages"} {
			res := a.send("GET", url, token, "")
			if reads != http.StatusOK {
				expect(t, res, reads, readBody)
			} else if res.Code != http.StatusOK {
				t.Errorf("%s: expected to read %s, got %d %s", when, url, res.Code, res.Body)
			}
		}
		if reads == http.StatusOK {
			if got := a.readChat(t, token, id).CanSend; got != (sends == http.StatusCreated) {
				t.Errorf("%s: canSend is %v", when, got)
			}
		}
		res := a.write(token, id, messageID(number), "Salam")
		if sends != http.StatusCreated {
			expect(t, res, sends, sendBody)
		} else if res.Code != http.StatusCreated {
			t.Errorf("%s: expected to send, got %d %s", when, res.Code, res.Body)
		}
	}
	yourself := refusal("403", "Please verify your identity first.")
	theCandidate := refusal("403", "The candidate must verify their identity first.")

	check("full", full, 200, 201, "", "")
	check("reader", reader, 200, 403, "", noPermission)
	check("wali", wali, 200, 403, "", noPermission)
	check("assistant", assistant, 403, 403, noPermission, noPermission)
	check("alone", alone, 409, 409, noProfile, noProfile)
	check("the candidate", ali, 200, 201, "", "")

	a.exec(t, "UPDATE representatives SET verification_status = 'expired' WHERE first_name = 'Farhan'")
	check("not verified", full, 403, 403, yourself, yourself)
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")
	check("candidate not verified", full, 403, 403, theCandidate, theCandidate)
	check("the candidate, not verified", ali, 200, 403, "", yourself)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")

	// A card needs the permission to open profiles.
	if a.readChat(t, full, id).Candidate == nil || a.readChat(t, reader, id).Candidate != nil {
		t.Error("expected a card for who may browse, and none for the other")
	}
	a.end(t, ali, with)
	check("ended", full, 200, 409, "", chatEnded)
	check("ended, the candidate", hafsa, 200, 409, "", chatEnded)
}

// AC-7 (AC-ROL-003)
func TestARemovedRepresentativeGetsNoFurtherMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	sana := a.represent(t, "Sana", "Ali", "assistant", "browse")
	server := a.serve(t)
	his, brother := open(t, server, ali), open(t, server, farhan)
	hers, sister := open(t, server, hafsa), open(t, server, sana)

	// Everyone gets the message as they would read it.
	sent := a.writeWell(t, farhan, id, 1, "From Farhan")
	sent.Receipt = new("sent")
	brother.expectEvent(t, messageEvent(t, id, sent))
	sent.SentByMe = false
	his.expectEvent(t, messageEvent(t, id, sent))
	for _, p := range []*phone{brother, his} {
		p.expectEvent(t, receiptsEvent(id, 1, "delivered"))
	}
	sent.Mine, sent.SentBy, sent.Receipt = false, &sender{"Farhan", "brother"}, nil
	hers.expectEvent(t, messageEvent(t, id, sent))

	// Without a valid ID he may not read, so he gets nothing.
	a.exec(t, "UPDATE representatives SET verification_status = 'expired' WHERE first_name = 'Farhan'")
	sent = a.writeWell(t, hafsa, id, 10, "Not for Farhan")
	his.expectEvent(t, event(t, id, sent, false))
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	// The same without Ali's. Nobody can write to Ali then (M6-10), but other events still come.
	his.expectPresence(t, id, "online")
	brother.expectPresence(t, id, "online")
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")
	expect(t, a.write(hafsa, id, messageID(11), "Salam"), http.StatusConflict, unavailable)
	a.switchChat(t, hafsa, true, false)
	his.expectPresence(t, id, "hidden")
	brother.expectNoPresence(t)
	a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
	brother.expectNoEvent(t)

	expect(t, a.send("DELETE", a.linkURL(t, "Farhan"), ali, ""), http.StatusNoContent, "")
	sent = a.writeWell(t, hafsa, id, 2, "Only for Ali")
	his.expectEvent(t, event(t, id, sent, false))
	brother.expectNoEvent(t)
	sister.expectNoEvent(t)
	expect(t, a.send("GET", chatsURL+"/"+id+"/messages", farhan, ""), http.StatusConflict, noProfile)
	expect(t, a.write(farhan, id, messageID(3), "Salam"), http.StatusConflict, noProfile)

	// His old message keeps his name.
	messages := a.readMessages(t, hafsa, id)
	if got := messages[len(messages)-1].label(); got != "theirs, Farhan (brother)" {
		t.Errorf("expected Farhan's label, got %q", got)
	}
}

// AC-9
func TestTheOtherSideSeesWhoReadsAlong(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	expectReaders := func(token string, want ...string) {
		t.Helper()
		if got := a.readChat(t, token, id).ChatReaders; got == nil || !slices.Equal(got, want) {
			t.Errorf("expected the readers %q, got %q", want, got)
		}
	}
	expectReaders(hafsa)
	a.represent(t, "Farhan", "Ali", "full_manager", "browse", "read_conversations")
	expectReaders(hafsa, "representative")
	expectReaders(ali) // about her side, where nobody reads along
	a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expectReaders(hafsa, "wali", "representative")

	res := a.send("PATCH", a.linkURL(t, "Farhan"), ali, `{"permissions":["browse"]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
	expectReaders(hafsa, "wali")
}
