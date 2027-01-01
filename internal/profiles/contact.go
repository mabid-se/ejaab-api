package profiles

import (
	"regexp"
	"strings"
	"unicode"
)

// between is what people write between the digits of a phone number: spaces, dots,
// hyphens and brackets. \p{Z} is every kind of space, \p{Pd} every kind of hyphen.
const between = `[\s\p{Z}\p{Pd}.()\[\]]`

var (
	phoneNumber = regexp.MustCompile(`[0-9](?:` + between + `*[0-9]){6,}`) // 7 or more digits
	twoYears    = regexp.MustCompile(`\b(?:19|20)[0-9]{2}` + between + `+(?:19|20)[0-9]{2}\b`)

	// A user name, such as @ali, or an email address, which has an @ with a name after it too.
	nameOrEmail = regexp.MustCompile(`[\p{L}\p{N}._%+-]*@[\p{L}\p{N}_][\p{L}\p{N}._-]*`)

	// A web address. (?i) means that capitals make no difference, and \b is the start or end of
	// a word, so "awww.so nice" is fine. ".net" is not in the list, because "ASP.NET developer"
	// is a normal job title. Endings that are also words, such as ".me", only count with a /
	// after them, as in "t.me/ali".
	webAddress = regexp.MustCompile(`(?i)https?:|\bwww\.[\p{L}\p{N}]|` +
		`[\p{L}\p{N}]\.(?:(?:com|org|info|edu|pk|uk|ae)\b|(?:me|io|ly|net)/)`)
)

// contactProblem is the message for an answer with contact details.
const contactProblem = "Please remove contact details, such as phone numbers, emails and links."

// hasContactDetails says whether a text has a phone number, an email address, a
// web address or a user name. People exchange these only after they connect
// (DEC-095). It can't find every trick, such as a number written in words.
func hasContactDetails(text string) bool {
	text = strings.Map(latinDigit, text)
	text = twoYears.ReplaceAllString(text, "years") // "2015-2019" is not a phone number
	return phoneNumber.MatchString(text) || nameOrEmail.MatchString(text) || webAddress.MatchString(text)
}

// HasLink says whether a chat message has a web address. Phone numbers, email addresses and user
// names are fine there, because the two are connected (M6-05). So these are taken out first:
// the "example.com" in "ali@example.com" is not a link.
func HasLink(text string) bool {
	return webAddress.MatchString(nameOrEmail.ReplaceAllString(text, " "))
}

// latinDigit changes the digits of other alphabets, such as Urdu ۳, to 0 to 9.
func latinDigit(char rune) rune {
	if !unicode.IsDigit(char) {
		return char
	}
	// Unicode always keeps the ten digits of an alphabet together, in order. So the
	// number of digits just before this one is its value.
	value := rune(0)
	for value < 9 && unicode.IsDigit(char-value-1) {
		value++
	}
	return '0' + value
}
