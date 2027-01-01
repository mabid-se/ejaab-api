package invitations

import (
	"strings"
	"testing"
)

// M5-12, AC-8
func TestInvitationsAndConnectionsNeverHaveANumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	const number = "+923001234567"
	for _, name := range []string{"Ali", "Hafsa"} {
		a.change(t, name, "phone_number = '"+number+"', phone_visibility = 'open'")
	}
	expectNone := func(url, token, name string) {
		t.Helper()
		got := a.send("GET", url, token, "").Body.String()
		if !strings.Contains(got, name) || strings.Contains(got, "phone") || strings.Contains(got, number) {
			t.Errorf("%s: expected a card of %s without a number, got %s", url, name, got)
		}
	}
	sent := a.invite(t, ali, "Hafsa")
	expectNone(sentURL, ali, "Hafsa")
	expectNone(receivedURL, hafsa, "Ali")
	a.answerWell(t, hafsa, sent.ID, "accept")
	expectNone(connectionsURL, ali, "Hafsa")
}
