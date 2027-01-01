package chat_test

import (
	"bytes"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

var (
	wrongImage  = fieldRefusal("image", "Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high.")
	manyImages  = refusal("429", "Too many images today. Please try again tomorrow.")
	photosOff   = refusal("503", "Photos are not available right now. Please try again.")
	notVerified = refusal("403", "Please verify your identity first.")
)

func (a *app) sendImage(token, chatID string, number int, file string) *httptest.ResponseRecorder {
	return a.send("PUT", chatsURL+"/"+chatID+"/images/"+messageID(number), token, file)
}

// sendImageWell sends a picture that gets this score from the model, and expects that to work.
func (a *app) sendImageWell(t *testing.T, token, chatID string, number int, score string) message {
	t.Helper()
	a.score = score
	var sent message
	read(t, a.sendImage(token, chatID, number, testr2.Picture(t, 400, 400)), http.StatusCreated, &sent)
	return sent
}

// expectImages checks what someone reads in a chat, the newest first: the text of each message, or
// the status of its image.
func (a *app) expectImages(t *testing.T, token, chatID string, want ...string) {
	t.Helper()
	var got []string
	for _, one := range a.readMessages(t, token, chatID) {
		if one.Image == nil {
			got = append(got, one.Text)
			continue
		}
		got = append(got, one.Image.Status)
		if (one.Image.URL == nil) != (one.Image.Status == "rejected") || one.Text != "" {
			t.Errorf("expected a link unless it is rejected, and no text, got %+v", one)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("expected %q, got %q", want, got)
	}
}

// expectNothingOf checks that this person has no sign of an image: the chat is as before.
func (a *app) expectNothingOf(t *testing.T, token, chatID string, number int, chat string) {
	t.Helper()
	a.expectChats(t, token, chat)
	id := messageID(number)
	expect(t, a.send("GET", chatsURL+"/"+chatID+"/messages?before="+id, token, ""), http.StatusNotFound, noSuchMessage)
	expect(t, a.send("POST", chatsURL+"/"+chatID+"/read", token, `{"messageId":"`+id+`"}`), http.StatusNotFound, noSuchMessage)
}

// download opens a link, as the app does.
func download(t *testing.T, link *string) string {
	t.Helper()
	if link == nil {
		t.Fatal("expected a link")
	}
	res, err := http.Get(*link)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	file, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("expected the picture, got %d %v", res.StatusCode, err)
	}
	return string(file)
}

// moderator returns the Authorization token of Omar, who checks the images.
func (a *app) moderator(t *testing.T) string {
	t.Helper()
	a.exec(t, `WITH omar AS (INSERT INTO admin_users (email, role) VALUES ('omar@example.com', 'moderator') RETURNING id)
		INSERT INTO admin_sessions (admin_id, token_hash, expires_at) SELECT id, $1, now() + interval '1 hour' FROM omar`,
		auth.HashToken("omar-token"))
	return "omar-token"
}

func (a *app) decide(token string, number int, decision string) *httptest.ResponseRecorder {
	return a.send("POST", "/api/v1/admin/chat-images/"+messageID(number)+"/"+decision, token, "")
}

// AC-1 (NFR-005) and AC-7
func TestANormalImageArrivesWithoutThePlaceInIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	expect(t, a.send("PUT", chatsURL+"/"+id+"/archive", hafsa, ""), http.StatusNoContent, "")
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)

	a.score = "0.19"
	var sent message
	read(t, a.sendImage(ali, id, 1, testr2.WithHiddenData(testr2.Picture(t, 640, 400))), http.StatusCreated, &sent)

	if sent.ID != messageID(1) || !sent.Mine || sent.Text != "" || sent.EditableUntil != nil || sent.Image == nil ||
		sent.Image.Status != "delivered" || *sent.Receipt != "delivered" {
		t.Fatalf("expected a delivered image that can't be edited, got %+v", sent)
	}
	his.expectEvent(t, event(t, id, sent, true))
	hers.expectEvent(t, event(t, id, sent, false))
	a.expectImages(t, hafsa, id, "delivered")
	a.expectChats(t, hafsa, "Ali open, card, 1 unread, last: ") // and back from the archive

	file := download(t, a.readMessages(t, hafsa, id)[0].Image.URL)
	if size, err := jpeg.DecodeConfig(strings.NewReader(file)); err != nil || size.Width != 640 || size.Height != 400 {
		t.Errorf("expected the picture of 640 x 400, got %+v %v", size, err)
	}
	for name, stored := range a.images.Files() {
		if strings.Contains(stored, "Exif") || strings.Contains(stored, "31.5204") || stored != file {
			t.Error("expected one file without the hidden data")
		}
		if name == messageID(1) {
			t.Error("the file must not have the ID that the app made")
		}
	}
}

// AC-1: whoever has the app closed is notified, as of a text.
func TestANormalImageNotifies(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.notices.Expect(t, "hafsa@example.com: You have a new invitation.", "ali@example.com: An invitation was accepted.")
	a.sendImageWell(t, ali, id, 1, "0")
	a.notices.Expect(t, "hafsa@example.com"+newMessage)
}

// AC-2 (AC-CHT-008) and AC-3: only the side of the sender knows about the image.
func TestAnImageThatIsNotDeliveredLeavesNoSign(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, score, status string }{
		{"the lowest rejected", "0.9", "rejected"},
		{"clearly explicit", "1", "rejected"},
		{"the lowest in review", "0.2", "in_review"},
		{"the highest in review", "0.89", "in_review"},
		{"the model gives no answer", "", "in_review"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
			id := a.connect(t, ali, hafsa, "Hafsa").ChatID
			farhan := a.represent(t, "Farhan", "Ali", "wali", "read_conversations")
			usman := a.represent(t, "Usman", "Hafsa", "full_manager", "send_messages", "read_conversations")
			a.writeWell(t, ali, id, 1, "Salam")
			a.expectImages(t, hafsa, id, "Salam")
			a.notices.Expect(t, "hafsa@example.com: You have a new invitation.", "ali@example.com: An invitation was accepted.",
				"hafsa@example.com"+newMessage, "usman@example.com"+newMessage)
			a.exec(t, "UPDATE chat_members SET notified_at = NULL") // so a new message would notify
			server := a.serve(t)
			his, hers := open(t, server, ali), open(t, server, hafsa)

			sent := a.sendImageWell(t, ali, id, 2, c.score)

			if sent.Image == nil || sent.Image.Status != c.status || *sent.Receipt != "sent" {
				t.Fatalf("expected %s, got %+v", c.status, sent)
			}
			his.expectEvent(t, event(t, id, sent, true)) // his other phones
			for _, token := range []string{ali, farhan} {
				a.expectImages(t, token, id, c.status, "Salam")
			}
			hers.expectNoEvent(t)
			for token, card := range map[string]string{hafsa: "card, ", usman: ""} { // Usman may not browse
				a.expectImages(t, token, id, "Salam")
				a.expectNothingOf(t, token, id, 2, "Ali open, "+card+"1 unread, last: Salam")
			}
			a.notices.Expect(t)
			if len(a.images.Files()) != 1 {
				t.Error("expected that the file is kept")
			}

			// Later messages don't show it either, and it never counts as delivered or read.
			a.writeWell(t, ali, id, 3, "Are you there?")
			expect(t, a.send("POST", chatsURL+"/"+id+"/read", hafsa, `{"messageId":"`+messageID(3)+`"}`), http.StatusNoContent, "")
			a.expectImages(t, hafsa, id, "Are you there?", "Salam")
			list := a.readMessages(t, ali, id)
			if *list[0].Receipt != "read" || *list[1].Receipt != "sent" || *list[2].Receipt != "read" {
				t.Errorf("expected read, sent, read, got %s, %s, %s", *list[0].Receipt, *list[1].Receipt, *list[2].Receipt)
			}
			if got := a.query(t, "SELECT (opened_at IS NULL)::text FROM messages WHERE id = $1", messageID(2)); got != "true" {
				t.Error("expected that the image was not opened")
			}
		})
	}
}

// AC-2: the chat stays in her archive, because nothing arrived.
func TestAnImageThatIsNotDeliveredLeavesTheArchiveAlone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	expect(t, a.send("PUT", chatsURL+"/"+id+"/archive", hafsa, ""), http.StatusNoContent, "")
	a.sendImageWell(t, ali, id, 1, "0.5")
	a.expectChats(t, hafsa) // nothing in the inbox
	expect(t, a.decide(a.moderator(t), 1, "approve"), http.StatusNoContent, "")
	a.expectChats(t, hafsa, "Ali open, card, 1 unread, last: ")
}

// AC-4: an approved image arrives as a new message at that moment.
func TestAnApprovedImageArrivesAsANewMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	waiting := a.sendImageWell(t, ali, id, 1, "0.5")
	a.writeWell(t, hafsa, id, 2, "Salam")
	a.writeWell(t, ali, id, 3, "Look at this")
	a.expectImages(t, hafsa, id, "Look at this", "Salam")
	expect(t, a.send("POST", chatsURL+"/"+id+"/read", hafsa, `{"messageId":"`+messageID(3)+`"}`), http.StatusNoContent, "")
	a.expectImages(t, ali, id, "Look at this", "Salam", "in_review")
	a.notices.Expect(t, "hafsa@example.com: You have a new invitation.", "ali@example.com: An invitation was accepted.",
		"ali@example.com"+newMessage, "hafsa@example.com"+newMessage)
	omar := a.moderator(t)
	his := open(t, a.serve(t), ali)

	expect(t, a.decide(omar, 1, "approve"), http.StatusNoContent, "")

	a.notices.Expect(t, "hafsa@example.com"+newMessage) // her app is closed
	a.expectChats(t, hafsa, "Ali open, card, 1 unread, last: ")
	arrived := a.readMessages(t, ali, id)[0]
	if !arrived.SentAt.After(waiting.SentAt) || arrived.Image == nil || arrived.Image.Status != "delivered" {
		t.Errorf("expected the image with the time of the approval, got %+v", arrived)
	}
	select {
	case got := <-his.events:
		if !strings.Contains(got, `"type":"message_changed"`) || !strings.Contains(got, `"status":"delivered"`) || !strings.Contains(got, messageID(1)) {
			t.Errorf("expected the changed message, got %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Error("expected an event, got none")
	}
	a.expectImages(t, ali, id, "delivered", "Look at this", "Salam")
	a.expectImages(t, hafsa, id, "delivered", "Look at this", "Salam")

	// Only the first decision counts.
	expect(t, a.decide(omar, 1, "reject"), http.StatusConflict, refusal("409", "This was already decided."))
	a.expectImages(t, hafsa, id, "delivered", "Look at this", "Salam")
}

// AC-4: her open app gets it as any new message.
func TestAnApprovedImageArrivesLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.sendImageWell(t, ali, id, 1, "0.5")
	hers := open(t, a.serve(t), hafsa)
	expect(t, a.decide(a.moderator(t), 1, "approve"), http.StatusNoContent, "")
	select {
	case got := <-hers.events:
		if !strings.Contains(got, `"type":"message"`) || !strings.Contains(got, `"status":"delivered"`) || !strings.Contains(got, `"mine":false`) {
			t.Errorf("expected a new message, got %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Error("expected an event, got none")
	}
	if got := a.readMessages(t, ali, id)[0]; *got.Receipt != "delivered" {
		t.Errorf("expected delivered, got %s", *got.Receipt)
	}
}

// AC-4: a rejected one stays hidden from her, and he sees that it was not delivered.
func TestARejectedImageNeverArrives(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	sent := a.sendImageWell(t, ali, id, 1, "0.5")
	server := a.serve(t)
	his, hers := open(t, server, ali), open(t, server, hafsa)
	expect(t, a.decide(a.moderator(t), 1, "reject"), http.StatusNoContent, "")
	sent.Image = &picture{Status: "rejected"}
	his.expectEvent(t, eventOf(t, "message_changed", id, sent))
	hers.expectNoEvent(t)
	a.expectImages(t, ali, id, "rejected")
	a.expectNothingOf(t, hafsa, id, 1, "Ali open, card, 0 unread")
}

// AC-5: while it waited, something closed the chat. An approval then changes nothing for her.
func TestAnApprovedImageIsNotDeliveredInAClosedChat(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"ended":                      "UPDATE connections SET ended_at = now()",
		"the recipient's ID expired": "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Hafsa'",
		"the sender's ID expired":    "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'",
		"the sender is deleted":      "UPDATE accounts SET deleted_at = now() WHERE email = 'ali@example.com'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
			id := a.connect(t, ali, hafsa, "Hafsa").ChatID
			a.sendImageWell(t, ali, id, 1, "0.5")
			hers := open(t, a.serve(t), hafsa)
			a.exec(t, change)
			expect(t, a.decide(a.moderator(t), 1, "approve"), http.StatusNoContent, "")
			hers.expectNoEvent(t)
			a.expectImages(t, hafsa, id)

			// Not later either, when the chat is open again.
			a.exec(t, "UPDATE connections SET ended_at = NULL")
			a.exec(t, "UPDATE candidates SET verification_status = 'verified'")
			a.exec(t, "UPDATE accounts SET deleted_at = NULL")
			a.expectImages(t, hafsa, id)
			a.expectImages(t, ali, id, "rejected")
		})
	}
}

// AC-8
func TestThirtyImagesADay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	withHafsa, withSara := a.connect(t, ali, hafsa, "Hafsa").ChatID, a.connect(t, ali, sara, "Sara").ChatID
	a.wrote(t, "Ali", withHafsa, 5, 25*time.Hour) // too long ago to count
	a.wrote(t, "Ali", withHafsa, 29, 2*time.Hour)
	a.exec(t, `INSERT INTO chat_images (message_id, file, status, sent_at)
		SELECT id, gen_random_uuid(), CASE WHEN position % 2 = 0 THEN 'rejected' ELSE 'delivered' END, created_at FROM messages`)
	a.sendImageWell(t, ali, withSara, 1, "0.95") // rejected ones count, and all chats together
	for _, chat := range []string{withHafsa, withSara} {
		expect(t, a.sendImage(ali, chat, 2, testr2.Picture(t, 400, 400)), http.StatusTooManyRequests, manyImages)
	}
	if got := len(a.images.Files()); got != 1 {
		t.Errorf("expected that a refused image is not stored, got %d files", got)
	}
	a.writeWell(t, ali, withHafsa, 3, "Texts still work")
	a.sendImageWell(t, hafsa, withHafsa, 4, "0")

	a.later = 23 * time.Hour
	a.sendImageWell(t, ali, withHafsa, 2, "0")
}

// AC-9
func TestOnlyWhoReadsTheChatGetsALink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Bilal", "male")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	wali := a.represent(t, "Farhan", "Ali", "wali", "read_conversations")
	other := a.represent(t, "Usman", "Ali", "full_manager", "browse") // not the chats
	sent := a.sendImageWell(t, ali, id, 1, "0")
	if !strings.Contains(*sent.Image.URL, "X-Amz-Expires=900&") { // seconds
		t.Errorf("expected a link for 15 minutes, got %s", *sent.Image.URL)
	}
	a.expectImages(t, wali, id, "delivered")
	for _, c := range []struct {
		token  string
		status int
		body   string
	}{{bilal, http.StatusNotFound, chatNotFound}, {other, http.StatusForbidden, noPermission}, {"", http.StatusUnauthorized, logInAgain}} {
		expect(t, a.send("GET", chatsURL+"/"+id+"/messages", c.token, ""), c.status, c.body)
		expect(t, a.sendImage(c.token, id, 2, testr2.Picture(t, 400, 400)), c.status, c.body)
	}
	expect(t, a.sendImage(wali, id, 2, testr2.Picture(t, 400, 400)), http.StatusForbidden, noPermission)
	a.exec(t, "UPDATE candidates SET verification_status = 'expired' WHERE first_name = 'Ali'")
	expect(t, a.sendImage(ali, id, 2, testr2.Picture(t, 400, 400)), http.StatusForbidden, notVerified)
	if len(a.images.Files()) != 1 {
		t.Error("expected that no other image is stored")
	}
}

// AC-10
func TestTheSameImageIsSavedOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	with := a.connect(t, ali, hafsa, "Hafsa")
	id := with.ChatID
	a.score = "0"
	file := testr2.Picture(t, 400, 400)
	var group sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		group.Go(func() { codes[i] = a.sendImage(ali, id, 1, file).Code })
	}
	group.Wait()
	slices.Sort(codes)
	if want := []int{200, 200, 200, 200, 201}; !slices.Equal(codes, want) {
		t.Errorf("expected %v, got %v", want, codes)
	}
	a.expectImages(t, hafsa, id, "delivered")
	if got := len(a.images.Files()); got != 1 {
		t.Errorf("expected one file, got %d", got)
	}

	// An ID belongs to one message.
	a.writeWell(t, ali, id, 2, "Salam")
	expect(t, a.sendImage(ali, id, 2, file), http.StatusBadRequest, sendIDAgain)
	expect(t, a.sendImage(hafsa, id, 1, file), http.StatusBadRequest, sendIDAgain)
	expect(t, a.write(ali, id, messageID(1), "Salam"), http.StatusBadRequest, sendIDAgain)
	expect(t, a.send("PUT", chatsURL+"/"+id+"/images/not-an-id", ali, file), http.StatusBadRequest, sendIDAgain)
	expect(t, a.edit(ali, id, 1, "Salam"), http.StatusConflict, tooLate) // an image can't be edited

	// The app learns that it was saved, also when the chat ended since then.
	a.end(t, hafsa, with)
	if res := a.sendImage(ali, id, 1, file); res.Code != http.StatusOK {
		t.Errorf("expected 200, got %d %s", res.Code, res.Body)
	}
	expect(t, a.sendImage(ali, id, 3, file), http.StatusConflict, chatEnded)
}

func TestABadFileIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	good := testr2.Picture(t, 400, 400)
	for name, file := range map[string]string{
		"empty": "", "text": "not a picture", "cut off": good[:len(good)/2], "too small": testr2.Picture(t, 399, 400),
		"too wide": testr2.Picture(t, 4097, 400), "too big": good + string(bytes.Repeat([]byte{0}, 3<<20)),
	} {
		t.Log(name)
		expect(t, a.sendImage(ali, id, 1, file), http.StatusBadRequest, wrongImage)
	}
	a.expectImages(t, ali, id)
}

func TestWithoutFileStorageNoImageIsSent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.images.Refuse("PUT")
	expect(t, a.sendImage(ali, id, 1, testr2.Picture(t, 400, 400)), http.StatusServiceUnavailable, photosOff)
	a.expectImages(t, ali, id)
}

// The chat can end while the image is stored and checked. Nothing is then saved.
func TestAChatThatEndsDuringTheCheckGetsNoImage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.score = "0"
	a.images.BeforePut = func() { a.exec(t, "UPDATE connections SET ended_at = now()") }
	expect(t, a.sendImage(ali, id, 1, testr2.Picture(t, 400, 400)), http.StatusConflict, chatEnded)
	a.expectImages(t, ali, id)
	if len(a.images.Files()) != 0 {
		t.Error("expected that the file is deleted")
	}
}
