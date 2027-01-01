package chat_test

import (
	"net/http"
	"testing"
)

var unavailable = refusal("409", "This member is temporarily unavailable.")

// AC-1 (AC-CHT-004) to AC-8: what Ali sees and can do for every state of Hafsa. He is never told
// that the state changed: the next request shows it.
func TestAChatFollowsTheStateOfTheOtherPerson(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	a.writeWell(t, ali, with.ChatID, 1, "Salam")
	a.represent(t, "Usman", "Hafsa", "wali", "read_conversations")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations", "browse")
	open(t, a.serve(t), hafsa) // she is online all the time

	const (
		isOpen    = "Hafsa open, card, 0 unread, last: "
		isPaused  = "Hafsa paused, 0 unread, last: "
		isEnded   = "Hafsa ended, 0 unread, last: "
		isDeleted = "Deleted member deleted, 0 unread, last: "
	)
	last, number := "Salam", 1
	check := func(name, change, chat, refused string) {
		t.Helper()
		t.Log(name)
		a.exec(t, change)
		presence, canWrite := "hidden", refused == ""
		if canWrite {
			presence = "online"
		}
		for _, token := range []string{ali, farhan} { // his representative sees the same
			a.expectPresence(t, token, with.ChatID, presence)
			a.expectChats(t, token, chat+last)
			var one chatAnswer
			read(t, a.send("GET", chatsURL+"/"+with.ChatID, token, ""), http.StatusOK, &one)
			if one.CanSend != canWrite || one.ChatReaders == nil || (len(one.ChatReaders) == 0) != (chat == isDeleted) {
				t.Errorf("expected canSend %t, and readers unless she is deleted, got %+v", canWrite, one)
			}
		}
		var list struct{ Data []message }
		read(t, a.send("GET", chatsURL+"/"+with.ChatID+"/messages", ali, ""), http.StatusOK, &list)
		if len(list.Data) != number || (list.Data[0].EditableUntil != nil) != canWrite {
			t.Errorf("expected %d messages, editable: %t, got %+v", number, canWrite, list.Data)
		}
		if canWrite {
			number++
			last = name
			a.writeWell(t, ali, with.ChatID, number, last)
			return
		}
		expect(t, a.write(ali, with.ChatID, messageID(99), "Hello?"), http.StatusConflict, refused)
		expect(t, a.write(farhan, with.ChatID, messageID(98), "Hello?"), http.StatusConflict, refused)
		expect(t, a.send("PATCH", chatsURL+"/"+with.ChatID+"/messages/"+messageID(number), ali, `{"text":"Hello?"}`), http.StatusConflict, refused)
		// What was sent before, when the answer got lost, is still found.
		if res := a.write(ali, with.ChatID, messageID(number), last); res.Code != http.StatusOK {
			t.Errorf("expected 200, got %d %s", res.Code, res.Body)
		}
	}
	const hers = " WHERE first_name = 'Hafsa'"
	check("hidden", "UPDATE candidates SET profile_visibility = 'hidden'"+hers, isOpen, "")
	check("found a match", "UPDATE candidates SET profile_visibility = 'found_match'"+hers, isOpen, "")
	check("ID expired", "UPDATE candidates SET verification_status = 'expired'"+hers, isPaused, unavailable)
	check("verified again", "UPDATE candidates SET verification_status = 'verified'"+hers, isOpen, "")
	check("not approved", "UPDATE candidates SET approval_status = 'rejected'"+hers, isPaused, unavailable)
	check("profile deleted", "UPDATE candidates SET deleted_at = now()"+hers, isDeleted, chatEnded)
	check("account deleted", "WITH profile AS (UPDATE candidates SET deleted_at = NULL, approval_status = 'approved'"+hers+
		") UPDATE accounts SET deleted_at = now() WHERE email = 'hafsa@example.com'", isDeleted, chatEnded)
	check("account back", "UPDATE accounts SET deleted_at = NULL", isOpen, "")

	// AC-7: after the end, nothing says that she is unavailable too. Only deleted still shows.
	a.end(t, hafsa, with)
	check("ended and expired", "UPDATE candidates SET verification_status = 'expired'"+hers, isEnded, chatEnded)
	check("ended and deleted", "UPDATE candidates SET deleted_at = now()"+hers, isDeleted, chatEnded)
}

// AC-6: also nothing live shows that she is there.
func TestNothingLiveShowsWhoIsUnavailable(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	server := a.serve(t)
	his := open(t, server, ali)
	for _, c := range []struct{ change, back string }{
		{"verification_status = 'expired'", "verification_status = 'verified'"},
		{"approval_status = 'rejected'", "approval_status = 'approved'"},
	} {
		a.exec(t, "UPDATE candidates SET "+c.change+" WHERE first_name = 'Hafsa'")
		hers := open(t, server, hafsa)
		hers.typeInVain(t, id)
		his.expectNoEvent(t)
		a.switchChat(t, hafsa, true, false)
		a.switchChat(t, hafsa, true, true)
		his.typeInVain(t, id) // he can't write now
		hers.expectNoEvent(t)
		hers.conn.Close()
		his.expectNoPresence(t)
		a.exec(t, "UPDATE candidates SET "+c.back+" WHERE first_name = 'Hafsa'")
	}
	hers := open(t, server, hafsa)
	his.expectPresence(t, id, "online")
	hers.typeIn(t, id)
	his.expectEvent(t, typingEvent(id, "null"))
}
