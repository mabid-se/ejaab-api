package invitations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// noteRefused is the whole body of the answer to a note that can't be sent.
func noteRefused(message string) string {
	return `{"errors":[{"field":"note","message":"` + message + `"}],"message":"Please check the details you entered.","statusCode":400}`
}

// inviteWithNote sends an invitation to this candidate. The note can also be nil.
func (a *app) inviteWithNote(t *testing.T, token, name string, note any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"candidateId": a.id(t, name), "note": note})
	if err != nil {
		t.Fatal(err)
	}
	return a.send("POST", sendURL, token, string(body))
}

// expectNote checks the note of the only invitation in both lists. want is written as JSON.
func (a *app) expectNote(t *testing.T, sender, recipient, want string) {
	t.Helper()
	for _, c := range []struct{ url, token string }{{sentURL, sender}, {receivedURL, recipient}} {
		res := a.send("GET", c.url, c.token, "")
		var list struct{ Data []map[string]json.RawMessage }
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != 1 || string(list.Data[0]["note"]) != want {
			t.Errorf("%s: expected one invitation with the note %s, got %d %s", c.url, want, res.Code, res.Body)
		}
	}
}

// AC-1 and AC-7
func TestBothSidesReadTheNote(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "full_manager", "send_invitations")

	res := a.inviteWithNote(t, ali, "Hafsa", " Assalamu alaikum.\r\nWe are a Syed family from Multan. ")
	const want = `"Assalamu alaikum.\nWe are a Syed family from Multan."`
	if res.Code != http.StatusCreated || !strings.Contains(res.Body.String(), `"note":`+want) {
		t.Errorf("expected 201 and the note, got %d %s", res.Code, res.Body)
	}
	a.expectNote(t, ali, hafsa, want)

	a.exec(t, "TRUNCATE invitations CASCADE")
	if res := a.inviteWithNote(t, farhan, "Hafsa", "السلام علیکم"); res.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d %s", res.Code, res.Body)
	}
	a.expectNote(t, ali, hafsa, `"السلام علیکم"`)
	a.expectList(t, receivedURL, hafsa, "Ali pending by Farhan, brother")
}

// AC-2
func TestAnInvitationNeedsNoNote(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.invite(t, ali, "Hafsa") // left out
	a.expectNote(t, ali, hafsa, "null")
	for _, empty := range []any{nil, "", " \n\t "} {
		a.exec(t, "TRUNCATE invitations CASCADE")
		if res := a.inviteWithNote(t, ali, "Hafsa", empty); res.Code != http.StatusCreated {
			t.Errorf("%q: expected 201, got %d %s", empty, res.Code, res.Body)
		}
		a.expectNote(t, ali, hafsa, "null")
	}
}

// AC-3 to AC-6
func TestANoteThatIsNotAllowedSendsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	const (
		contact = "Please remove contact details, such as phone numbers, emails and links."
		demand  = "Please remove demands about caste or complexion."
		tooLong = "Please use up to 300 characters."
	)
	for _, c := range []struct{ note, message string }{
		{"Call my father: 0300 1234567", contact},
		{"میرا نمبر ۰۳۰۰۱۲۳۴۵۶۷", contact},
		{"Write to ali@example.com", contact},
		{"See www.example.com", contact},
		{"We want only Rajput", demand},
		{"صرف اپنی ذات", demand},
		{"Looking for a fair girl", demand},
		{"ایک گوری لڑکی", demand},
		{strings.Repeat("ح", 301), tooLong},
	} {
		expect(t, a.inviteWithNote(t, ali, "Hafsa", c.note), http.StatusBadRequest, noteRefused(c.message))
	}
	a.expectList(t, sentURL, ali)
	a.expectLeft(t, ali, 30)
	a.sent.Expect(t)

	// Spaces around the note don't count, and an Urdu letter is one character.
	if res := a.inviteWithNote(t, ali, "Hafsa", " "+strings.Repeat("ح", 300)+" "); res.Code != http.StatusCreated {
		t.Errorf("expected 201 for 300 characters, got %d %s", res.Code, res.Body)
	}
}
