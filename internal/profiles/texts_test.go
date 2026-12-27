package profiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	textsURL   = "/api/v1/profile/texts"
	emptyTexts = `{"aboutMe":null,"aboutMyFamily":null,"lookingFor":null}`
)

// texts writes a request with these three texts. A text can also be nil.
func texts(aboutMe, aboutMyFamily, lookingFor any) string {
	text, _ := json.Marshal(map[string]any{"aboutMe": aboutMe, "aboutMyFamily": aboutMyFamily,
		"lookingFor": lookingFor}) // simple values like these always work
	return string(text)
}

func TestACandidateSavesTheirTextsWithLineBreaks(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPart(t, hafsa, "texts", emptyTexts)

	expect(t, a.send("PUT", textsURL, hafsa, texts(" I teach.\n\nI like books. ", "5 brothers, 2 sisters", "Someone kind")),
		http.StatusNoContent, "")

	a.expectPart(t, hafsa, "texts",
		`{"aboutMe":"I teach.\n\nI like books.","aboutMyFamily":"5 brothers, 2 sisters","lookingFor":"Someone kind"}`)
	a.expectPart(t, ali, "texts", emptyTexts) // only her own profile changed

	// None of these texts is needed to go live.
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect","photo"]`)
}

func TestATextHasUpTo1000Characters(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	const message = "Please use up to 1,000 characters."
	tooLong := strings.Repeat("a", 1001)

	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts(tooLong, nil, nil)), "aboutMe", message)
	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts("I teach.", tooLong, nil)), "aboutMyFamily", message)
	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts("I teach.", nil, tooLong)), "lookingFor", message)
	a.expectPart(t, hafsa, "texts", emptyTexts) // the other text was not saved either

	// An Urdu letter is two bytes, but counts as one character. Spaces around the
	// text don't count.
	long := strings.Repeat("ح", 1000)
	expect(t, a.send("PUT", textsURL, hafsa, texts(long, " "+long+"\n", long)), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "texts", `{"aboutMe":"`+long+`","aboutMyFamily":"`+long+`","lookingFor":"`+long+`"}`)
}

func TestATextWithContactDetailsIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	const message = "Please remove contact details, such as phone numbers, emails and links."

	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts("I teach.", "Call my father: 0300 1234567", nil)), "aboutMyFamily", message)
	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts("ali@example.com", nil, nil)), "aboutMe", message)
	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts(nil, nil, "See www.example.com")), "lookingFor", message)
	// A number on two lines is still a number, however the lines end.
	expectFieldError(t, a.send("PUT", textsURL, hafsa, texts("0300\r\n1234567", nil, nil)), "aboutMe", message)
	a.expectPart(t, hafsa, "texts", emptyTexts) // the other text was not saved either
}

func TestTextsCanBeEmptiedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	for _, empty := range []string{`{}`, texts(nil, nil, nil), texts("", "  ", "\n")} {
		expect(t, a.send("PUT", textsURL, hafsa, texts("I teach.", "We are five.", "Someone kind")), http.StatusNoContent, "")
		expect(t, a.send("PUT", textsURL, hafsa, empty), http.StatusNoContent, "")
		a.expectPart(t, hafsa, "texts", emptyTexts)
	}
}

func TestControlCharactersInATextAreCleaned(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	// Postgres can't save \x00. Line breaks from Windows become ordinary ones.
	expect(t, a.send("PUT", textsURL, hafsa, texts("I\x00teach.\r\nI read.", nil, nil)), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "texts", `{"aboutMe":"I teach.\nI read.","aboutMyFamily":null,"lookingFor":null}`)
}

func TestOnlyALoggedInCandidateSavesTexts(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.send("PUT", textsURL, a.signUp(t, "farhan", "representative"), `{}`), http.StatusConflict, noProfile)
	if res := a.send("PUT", textsURL, "", `{}`); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d %s", res.Code, res.Body)
	}
}
