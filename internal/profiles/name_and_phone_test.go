package profiles

import (
	"net/http"
	"testing"
)

const (
	namePrivacyURL = "/api/v1/profile/privacy/name"
	phoneURL       = "/api/v1/profile/phone"
	privatePhone   = `{"number":"+923001234567","visibility":"private"}` // a made-up number

	phoneProblem = "Please enter a phone number with its country code, such as +923001234567."
)

func TestTheFullNameIsShownUntilTheCandidateChoosesFirstNameOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPrivacyPart(t, hafsa, "firstNameOnly", "false")

	expect(t, a.send("PUT", namePrivacyURL, hafsa, `{"firstNameOnly":true}`), http.StatusNoContent, "")
	a.expectPrivacyPart(t, hafsa, "firstNameOnly", "true")
	a.expectPrivacyPart(t, ali, "firstNameOnly", "false") // only hers changed

	// Without an answer it must stay on, so a surname is never shown by accident.
	for _, body := range []string{`{}`, `{"firstNameOnly":null}`} {
		expectFieldError(t, a.send("PUT", namePrivacyURL, hafsa, body), "firstNameOnly", chooseOption)
	}
	a.expectPrivacyPart(t, hafsa, "firstNameOnly", "true")

	expect(t, a.send("PUT", namePrivacyURL, hafsa, `{"firstNameOnly":false}`), http.StatusNoContent, "")
	a.expectPrivacyPart(t, hafsa, "firstNameOnly", "false")
}

func TestACandidateAddsChangesAndRemovesTheirPhoneNumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.expectPrivacyPart(t, hafsa, "phone", "null")

	expect(t, a.send("PUT", phoneURL, hafsa, privatePhone), http.StatusNoContent, "")
	a.expectPrivacyPart(t, hafsa, "phone", `{"number":"+923001234567","verified":false,"visibility":"private"}`)
	a.expectPrivacyPart(t, ali, "phone", "null") // only hers changed

	expect(t, a.send("PUT", phoneURL, hafsa, `{"number":"+447700900123","visibility":"open"}`), http.StatusNoContent, "")
	a.expectPrivacyPart(t, hafsa, "phone", `{"number":"+447700900123","verified":false,"visibility":"open"}`)

	for range 2 { // the second time there is no number, which is fine too
		expect(t, a.send("DELETE", phoneURL, hafsa, ""), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "phone", "null")
	}
	if left := a.query(t, "SELECT count(*)::text FROM candidates WHERE phone_number IS NOT NULL"); left != "0" {
		t.Errorf("expected no stored number, got %s", left)
	}
}

func TestAPhoneNumberNeedsAChoiceBetweenPrivateAndOpen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	bodies := []string{
		`{"number":"+923001234567"}`, `{"number":"+923001234567","visibility":null}`,
		`{"number":"+923001234567","visibility":""}`, `{"number":"+923001234567","visibility":"Private"}`,
		`{"number":"+923001234567","visibility":"verified_users"}`,
	}
	for _, body := range bodies {
		expectFieldError(t, a.send("PUT", phoneURL, hafsa, body), "visibility", "Please choose Private or Open.")
	}
	a.expectPrivacyPart(t, hafsa, "phone", "null")

	// A saved choice is not used again for a new number, and nothing changes.
	expect(t, a.send("PUT", phoneURL, hafsa, `{"number":"+447700900123","visibility":"open"}`), http.StatusNoContent, "")
	expectFieldError(t, a.send("PUT", phoneURL, hafsa, bodies[0]), "visibility", "Please choose Private or Open.")
	a.expectPrivacyPart(t, hafsa, "phone", `{"number":"+447700900123","verified":false,"visibility":"open"}`)
}

func TestABadlyWrittenPhoneNumberIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	expect(t, a.send("PUT", phoneURL, hafsa, privatePhone), http.StatusNoContent, "")

	for _, number := range []string{
		`"03001234567"`, `"923001234567"`, `"00923001234567"`, `"+0923001234567"`, // no + and country code
		`"+92 300 1234567"`, `"+92-300-1234567"`, `"+92300123456a"`, `"+۹۲۳۰۰۱۲۳۴۵۶۷"`,
		`"+9230012"`, `"+9230012345678901"`, // 7 and 16 digits
		`"+923001234567\n"`, `" +923001234567"`, `""`, `null`,
	} {
		body := `{"number":` + number + `,"visibility":"open"}`
		expectFieldError(t, a.send("PUT", phoneURL, hafsa, body), "number", phoneProblem)
	}
	expectFieldError(t, a.send("PUT", phoneURL, hafsa, `{"visibility":"open"}`), "number", phoneProblem)
	a.expectPrivacyPart(t, hafsa, "phone", `{"number":"+923001234567","verified":false,"visibility":"private"}`)

	// The shortest and the longest that are allowed: 8 and 15 digits.
	for _, number := range []string{"+92300123", "+923001234567890"} {
		expect(t, a.send("PUT", phoneURL, hafsa, `{"number":"`+number+`","visibility":"open"}`), http.StatusNoContent, "")
	}
}
