package profiles

import (
	"regexp"
	"strings"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// Flag is a part of a text that may break the rule about caste and complexion (DEC-073).
// In a profile it only helps a moderator to look, who then decides. A note is refused (M5-03).
type Flag struct {
	Field string `json:"field"`
	Rule  string `json:"rule"` // "complexion" or "caste"
	Text  string `json:"text"` // the part that was found, as the person wrote it
}

// The words that the owner agreed in the M3-04 spec, in small letters. Khan and Malik are
// left out on purpose, because they are very common names.
var (
	complexionWords = setOf("complexion", "skin colour", "white skin", "wheatish", "dusky", "gora", "gori", "goray",
		"gori rangat", "sanwla", "sanwli", "saaf rang", "گورا", "گوری", "سانولا", "سانولی", "رنگت")
	// "Fair" is only about the skin when one of these comes directly after it.
	wordsAfterFair = setOf("girl", "boy", "bride", "groom", "wife", "husband", "partner", "woman", "man", "lady",
		"skin", "colour")
	casteWords = setOf("caste", "biradari", "zaat", "ذات", "برادری", "rajput", "rajpoot", "syed", "sayyid", "sayed",
		"arain", "jatt", "jutt", "jat", "butt", "sheikh", "shaikh", "mughal", "mughul", "kamboh", "pathan", "awan",
		"gujjar", "qureshi", "ansari", "memon")
	// These turn a caste word into a demand, as in "only Rajput".
	demandWords = setOf("only", "must", "same", "within", "sirf", "صرف")

	// A sentence ends at a line break or at one of these marks, also the Urdu ones.
	sentence = regexp.MustCompile(`[^.!?۔؟\n]+`)
	// \p{L} is a letter of any alphabet, and \p{M} an accent or a vowel sign.
	word = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+`)
)

// setOf makes a list in which a word is quickly found.
func setOf(words ...string) map[string]bool {
	set := map[string]bool{}
	for _, one := range words {
		set[one] = true
	}
	return set
}

// FlagTexts checks every text that a candidate wrote. The list is never nil, so the
// dashboard never receives null.
func FlagTexts(candidate db.Candidate) []Flag {
	flags := []Flag{}
	flags = append(flags, flagText("aboutMe", candidate.AboutMe.String)...)
	flags = append(flags, flagText("aboutMyFamily", candidate.AboutMyFamily.String)...)
	flags = append(flags, flagText("lookingFor", candidate.LookingFor.String)...)
	return append(flags, flagText("jobTitle", candidate.JobTitle.String)...)
}

// flagText checks one text. "We are a Syed family" is fine in most texts, so a caste word
// only counts there next to a demand. Under "What I'm looking for" it always counts.
func flagText(field, text string) []Flag {
	var flags []Flag
	for _, part := range sentence.FindAllString(text, -1) {
		places := word.FindAllStringIndex(part, -1) // where each word starts and ends
		var words []string
		demand := field == "lookingFor"
		for _, place := range places {
			one := strings.ToLower(part[place[0]:place[1]])
			words = append(words, one)
			demand = demand || demandWords[one]
		}
		for i := 0; i < len(words); i++ {
			next := ""
			if i+1 < len(words) {
				next = words[i+1]
			}
			rule, last := "", i // last is the last word of what was found
			switch {
			case complexionWords[words[i]+" "+next] || words[i] == "fair" && wordsAfterFair[next]:
				rule, last = "complexion", i+1
			case complexionWords[words[i]]:
				rule = "complexion"
			case demand && casteWords[words[i]]:
				rule = "caste"
			default:
				continue
			}
			flags = append(flags, Flag{Field: field, Rule: rule, Text: part[places[i][0]:places[last][1]]})
			i = last
		}
	}
	return flags
}
