package chat_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

var (
	noLinks = fieldRefusal("text", "Please remove the link. Links are not allowed in chats.")
	tooFast = refusal("429", "You are sending messages too fast. Please wait a moment.")
	tooMany = refusal("429", "You have sent too many messages today. Please try again later.")
)

// wrote saves messages that this person sent some time ago.
func (a *app) wrote(t *testing.T, name, chatID string, count int, ago time.Duration) {
	t.Helper()
	a.exec(t, `INSERT INTO messages (id, chat_id, candidate_id, account_id, text, created_at)
		SELECT gen_random_uuid(), $2, sides.candidate_id, accounts.id, 'Earlier', $4
		FROM accounts, chat_sides AS sides, generate_series(1, $3::int)
		WHERE accounts.email = $1 AND sides.chat_id = $2
			AND sides.candidate_id IN (SELECT id FROM candidates WHERE account_id = accounts.id)`,
		email(name), chatID, count, time.Now().Add(-ago))
}

// AC-1 to AC-3
func TestAMessageHasNoLink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	expect(t, a.write(ali, id, messageID(1), "Look: bit.ly/abc"), http.StatusBadRequest, noLinks)
	a.expectMessages(t, hafsa, id)
	a.writeWell(t, ali, id, 1, "0300 1234567 or ali@example.com")
	a.expectMessages(t, hafsa, id, "0300 1234567 or ali@example.com")
}

// AC-4
func TestThirtyMessagesAMinute(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa, sara := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female"), a.candidate(t, "Sara", "female")
	withHafsa := a.connect(t, ali, hafsa, "Hafsa").ChatID
	withSara := a.connect(t, ali, sara, "Sara").ChatID
	for number := 1; number <= 15; number++ {
		a.writeWell(t, ali, withHafsa, number, fmt.Sprint(number))
		a.writeWell(t, ali, withSara, 100+number, fmt.Sprint(number))
	}
	for _, chat := range []string{withHafsa, withSara} {
		expect(t, a.write(ali, chat, messageID(200), "One more"), http.StatusTooManyRequests, tooFast)
	}
	a.writeWell(t, hafsa, withHafsa, 300, "Mine still works")

	a.later = time.Minute
	a.writeWell(t, ali, withHafsa, 200, "One more")
}

// AC-5
func TestAThousandMessagesADay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.wrote(t, "Ali", id, 5, 25*time.Hour) // too long ago to count
	a.wrote(t, "Ali", id, 999, 2*time.Hour)
	a.writeWell(t, ali, id, 1, "The last one")
	expect(t, a.write(ali, id, messageID(2), "One more"), http.StatusTooManyRequests, tooMany)

	a.later = 22 * time.Hour
	a.writeWell(t, ali, id, 2, "One more")
}

// AC-6
func TestARepresentativeHasTheirOwnLimit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_messages", "read_conversations")
	for number := 1; number <= 30; number++ {
		a.writeWell(t, farhan, id, number, fmt.Sprint(number))
	}
	expect(t, a.write(farhan, id, messageID(100), "One more"), http.StatusTooManyRequests, tooFast)
	a.writeWell(t, ali, id, 100, "From Ali")
}

// AC-7
func TestARepeatedMessageDoesNotCountAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	id := a.connect(t, ali, hafsa, "Hafsa").ChatID
	a.wrote(t, "Ali", id, 28, 0)
	a.writeWell(t, ali, id, 1, "Salam")
	repeat := func() {
		t.Helper()
		if res := a.write(ali, id, messageID(1), "Salam"); res.Code != http.StatusOK {
			t.Errorf("expected 200, got %d %s", res.Code, res.Body)
		}
	}
	repeat()
	a.writeWell(t, ali, id, 2, "Number 30")
	repeat() // also when no new message is allowed
	expect(t, a.write(ali, id, messageID(3), "One more"), http.StatusTooManyRequests, tooFast)
}

// AC-4: messages in different chats at the same moment can't pass the limit together.
func TestTheLimitAlsoCountsMessagesAtTheSameMoment(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	var chats []string
	for _, name := range []string{"Hafsa", "Sara", "Maryam", "Zainab"} {
		chats = append(chats, a.connect(t, ali, a.candidate(t, name, "female"), name).ChatID)
	}
	a.wrote(t, "Ali", chats[0], 29, 0)
	var group sync.WaitGroup
	answers := make([]*httptest.ResponseRecorder, len(chats))
	for i, chat := range chats {
		group.Go(func() { answers[i] = a.write(ali, chat, messageID(i+1), "Salam") })
	}
	group.Wait()
	var codes []int
	for _, res := range answers {
		codes = append(codes, res.Code)
	}
	slices.Sort(codes)
	if want := []int{201, 429, 429, 429}; !slices.Equal(codes, want) {
		t.Errorf("expected %v, got %v", want, codes)
	}
}
