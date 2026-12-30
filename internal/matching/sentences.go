package matching

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// The ready sentences of the explanations (DEC-102). {name} becomes the first name of the
// other person, and {their} becomes "her" or "his". They never have a score, never promise
// a happy marriage and never say that something is hidden.

// The last sentence of an explanation.
const (
	summaryAll     = "What you see here fits what you are looking for, so a conversation may be worthwhile."
	summaryMost    = "You agree on most of what matters to you, and the rest may be worth a conversation."
	summarySome    = "You agree on some of what matters to you, and the rest may be worth a conversation."
	summaryNeutral = "Every person is more than a list of preferences, so a conversation may be worthwhile."
)

// answerFacts say what the other person answered, for the fields with accepted values.
var answerFacts = map[string]map[string]string{
	"maritalStatus": {
		"never_married":       "{name} has never been married",
		"divorced":            "{name} is divorced",
		"widowed":             "{name} is widowed",
		"annulled":            "{name} had a marriage that was annulled",
		"divorce_in_progress": "{name} is going through a divorce",
	},
	"sect": {
		"sunni":       "{name} is Sunni",
		"shia":        "{name} is Shia",
		"just_muslim": "{name} identifies as just Muslim",
		"other":       "{name} belongs to another sect",
	},
	"movement": {
		"deobandi":            "{name} follows the Deobandi movement",
		"barelvi":             "{name} follows the Barelvi movement",
		"ahl_e_hadith_salafi": "{name} follows the Ahl-e-Hadith/Salafi movement",
		"twelver":             "{name} is a Twelver Shia",
		"ismaili":             "{name} is Ismaili",
		"bohra":               "{name} is Bohra",
		"other":               "{name} follows another movement",
	},
	"madhhab": {
		"hanafi":  "{name} follows the Hanafi madhhab",
		"shafii":  "{name} follows the Shafi'i madhhab",
		"maliki":  "{name} follows the Maliki madhhab",
		"hanbali": "{name} follows the Hanbali madhhab",
		"jafari":  "{name} follows the Ja'fari madhhab",
		"other":   "{name} follows another madhhab",
	},
	"practice": {
		"very_practising":       "{name} is very practising",
		"practising":            "{name} is practising",
		"moderately_practising": "{name} is moderately practising",
		"not_practising":        "{name} is not practising",
	},
	"prayer": {
		"always":    "{name} always prays",
		"usually":   "{name} usually prays",
		"sometimes": "{name} sometimes prays",
		"rarely":    "{name} rarely prays",
	},
	"hijab": {
		"hijab":   "{name} wears the hijab",
		"niqab":   "{name} wears the niqab",
		"neither": "{name} wears neither the hijab nor the niqab",
	},
	"beard": {
		"true":  "{name} has a beard",
		"false": "{name} does not have a beard",
	},
	"halalDiet": {
		"strictly_halal": "{name} eats strictly halal",
		"mostly":         "{name} eats mostly halal",
		"not_particular": "{name} is not particular about halal food",
	},
	"revert": {
		"true":  "{name} is a revert to Islam",
		"false": "{name} is not a revert to Islam",
	},
	"smoking": {
		"never":          "{name} never smokes",
		"occasionally":   "{name} smokes occasionally",
		"regularly":      "{name} smokes regularly",
		"trying_to_quit": "{name} is trying to quit smoking",
	},
}

// comparedAnswers are the words for a field where both people's own answers are compared.
type comparedAnswers struct {
	// yours has only the answers that can give "Worth discussing" or a Conflict. The other
	// ones, such as "Flexible", always match, and a match only says what the other answered.
	yours  map[string]string
	theirs map[string]string
}

var comparedFacts = map[string]comparedAnswers{
	"livingArrangement": {
		yours: map[string]string{
			"separate_home":        "You prefer a separate home",
			"with_my_family":       "You would like to live with your family",
			"with_partners_family": "You would live with {name}'s family",
		},
		theirs: map[string]string{
			"separate_home":        "{name} prefers a separate home",
			"with_my_family":       "{name} would like to live with {their} family",
			"with_partners_family": "{name} would live with your family",
			"flexible":             "{name} is flexible about living arrangements",
		},
	},
	"relocation": {
		yours: map[string]string{
			"partner_must_relocate": "You want a partner who relocates",
			"open_to_discussing":    "You are open to discussing relocation",
		},
		theirs: map[string]string{
			"willing":               "{name} is willing to relocate",
			"partner_must_relocate": "{name} wants a partner who relocates",
			"either":                "{name} is fine with either of you relocating",
			"open_to_discussing":    "{name} is open to discussing relocation",
		},
	},
	"futureChildren": {
		yours: map[string]string{
			"want":      "You want children",
			"dont_want": "You do not want children",
		},
		theirs: map[string]string{
			"want":      "{name} wants children",
			"dont_want": "{name} does not want children",
			"open":      "{name} is open about having children",
		},
	},
	"existingChildren": {
		yours: map[string]string{
			"no": "You prefer a partner without children",
		},
		theirs: map[string]string{
			"true":  "{name} has children",
			"false": "{name} has no children",
		},
	},
	"partnerCareer": {
		yours: map[string]string{
			"continue":           "You prefer a partner who continues working",
			"prefer_not_working": "You prefer a partner who does not work",
		},
		theirs: map[string]string{
			"continue_working": "{name} plans to continue working",
			"flexible":         "{name} is flexible about working after marriage",
			"plan_to_stop":     "{name} plans to stop working after marriage",
			"not_working":      "{name} is not working at the moment",
		},
	},
	"familyRole": {
		yours: map[string]string{
			"independent":    "You decide about marriage independently",
			"family_input":   "You decide about marriage with family input",
			"joint_decision": "You decide about marriage together with your family",
			"family_leads":   "Your family leads the decision about marriage",
		},
		theirs: map[string]string{
			"independent":    "{name} decides about marriage independently",
			"family_input":   "{name} decides about marriage with family input",
			"joint_decision": "{name} decides about marriage together with {their} family",
			"family_leads":   "{name} lets {their} family lead the decision about marriage",
		},
	},
	"marriageTimeline": {
		yours: map[string]string{
			"within_6_months": "You want to marry within 6 months",
			"6_to_12_months":  "You want to marry in 6 to 12 months",
			"1_to_2_years":    "You want to marry in 1 to 2 years",
			"not_sure":        "You are not sure yet when to marry",
		},
		theirs: map[string]string{
			"within_6_months": "{name} wants to marry within 6 months",
			"6_to_12_months":  "{name} wants to marry in 6 to 12 months",
			"1_to_2_years":    "{name} wants to marry in 1 to 2 years",
			"not_sure":        "{name} is not sure yet when to marry",
		},
	},
}

// sentenceFor writes the sentence about one preference. other must have only answers that
// the viewer may see, and names has the name of each option, by ID.
func sentenceFor(result fit, viewer, other matchable, preference db.Preference, names map[string]string, today time.Time) string {
	their := "her"
	if other.Gender == "male" {
		their = "his"
	}
	// Go idea: a Replacer changes several words in a text in one go.
	words := strings.NewReplacer("{name}", other.FirstName.String, "{their}", their)
	return words.Replace(templateFor(result, viewer, other, preference, names, today))
}

func templateFor(result fit, viewer, other matchable, preference db.Preference, names map[string]string, today time.Time) string {
	matches := result == compatible
	switch preference.Field {
	case "age":
		age := "{name} is " + strconv.Itoa(profiles.AgeOn(today, other.DateOfBirth.Time))
		if matches {
			return age + ", which is in the age range you prefer."
		}
		return age + ", which is outside the age range you prefer."
	case "heightCm": // without the number, because users choose between cm and feet (DEC-094)
		if matches {
			return "{name}'s height is in the range you prefer."
		}
		return "{name}'s height is outside the range you prefer."
	case "relocation":
		if viewer.CityID == other.CityID {
			return "You and {name} live in the same city, so nobody has to relocate."
		}
		if result == conflict && relocationFits.compare(viewer.Relocation, other.Relocation).fit != conflict {
			return "You and {name} live in different countries, and the countries chosen for relocation do not fit together."
		}
	case "language":
		if !matches {
			return "{name}'s profile does not list a language that you prefer."
		}
	}

	if facts, compared := comparedFacts[preference.Field]; compared {
		yourAnswer, theirAnswer := ownAnswers(viewer, other, preference.Field)
		yours, theirs := facts.yours[yourAnswer.String], facts.theirs[theirAnswer.String]
		switch result {
		case compatible:
			return theirs + ", which fits what you prefer."
		case worthDiscussing:
			return yours + ", and " + theirs + ". This is worth talking about."
		default:
			return yours + ", while " + theirs + "."
		}
	}

	fact := factAbout(other, preference, names)
	if matches {
		return fact + ", which fits what you prefer."
	}
	if (preference.Field == "country" || preference.Field == "city") && len(preference.AcceptedValues) <= 3 {
		return fact + " rather than " + joinNames(placeNames(preference.AcceptedValues, names), "or") + "."
	}
	return fact + ", which is different from what you prefer."
}

// factAbout says what the other person answered to a field with accepted values.
func factAbout(other matchable, preference db.Preference, names map[string]string) string {
	answers := other.answersTo(preference.Field)
	switch preference.Field {
	case "country":
		return "{name} lives in " + profiles.CountryName(answers[0])
	case "nationality":
		return "{name} is a citizen of " + joinNames(placeNames(answers, names), "and")
	case "city":
		if names[answers[0]] == "Other" {
			return "{name} lives in a city that is not on our list"
		}
		return "{name} lives in " + names[answers[0]]
	case "educationLevel":
		return "{name}'s education level is " + optionName(answers, names)
	case "fieldOfStudy":
		return "{name}'s field of study is " + optionName(answers, names)
	case "profession":
		return "{name}'s profession is " + optionName(answers, names)
	case "language": // only those that the viewer accepts
		var spoken []string
		for _, accepted := range preference.AcceptedValues {
			if slices.Contains(answers, accepted) {
				spoken = append(spoken, names[accepted])
			}
		}
		return "{name} speaks " + joinNames(spoken, "and")
	}
	return answerFacts[preference.Field][answers[0]]
}

// ownAnswers returns the two answers that are compared for a field in comparedFacts.
func ownAnswers(viewer, other matchable, field string) (yours, theirs pgtype.Text) {
	switch field {
	case "livingArrangement":
		return viewer.LivingArrangement, other.LivingArrangement
	case "relocation":
		return viewer.Relocation, other.Relocation
	case "futureChildren":
		return viewer.FutureChildren, other.FutureChildren
	case "existingChildren":
		return viewer.AcceptPartnerWithChildren, yesNoText(other.HasChildren)
	case "partnerCareer":
		return viewer.PartnerCareer, other.CareerPlan
	case "familyRole":
		return viewer.FamilyRole, other.FamilyRole
	default: // marriageTimeline
		return viewer.MarriageTimeline, other.MarriageTimeline
	}
}

// optionName writes an option with the one above it: "Civil" alone says little, and "Civil
// (Engineering)" does. The option itself comes first in the list.
func optionName(ids []string, names map[string]string) string {
	if len(ids) > 1 {
		return names[ids[0]] + " (" + names[ids[1]] + ")"
	}
	return names[ids[0]]
}

// placeNames returns the names of country codes, or of options from the list of cities. The
// first level of that list is countries, which have their code as the name.
func placeNames(places []string, names map[string]string) []string {
	var found []string
	for _, place := range places {
		if name, isOption := names[place]; isOption {
			place = name
		}
		if profiles.IsCountry(place) {
			place = profiles.CountryName(place)
		}
		found = append(found, place)
	}
	return found
}

// joinNames writes a list as in a sentence: "A, B or C".
func joinNames(names []string, lastWord string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + " " + lastWord + " " + names[last]
}
