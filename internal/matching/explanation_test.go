package matching

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const (
	agreeOnAll  = "What you see here fits what you are looking for, so a conversation may be worthwhile."
	agreeOnMost = "You agree on most of what matters to you, and the rest may be worth a conversation."
	agreeOnSome = "You agree on some of what matters to you, and the rest may be worth a conversation."
	neutral     = "Every person is more than a list of preferences, so a conversation may be worthwhile."
)

func yesNo(yes bool) pgtype.Bool { return pgtype.Bool{Bool: yes, Valid: true} }

// optionNames are the names of the options in these tests. The city list has countries on
// its first level, saved as a code.
var optionNames = map[string]string{
	lahore.String(): "Lahore", karachi.String(): "Karachi", "pakistan-id": "PK", "other-city-id": "Other",
	"civil-id": "Civil", "engineering-id": "Engineering", "masters-id": "Master's", "teacher-id": "Lecturer",
	"education-id": "Education", "urdu-id": "Urdu", "english-id": "English", "arabic-id": "Arabic",
}

// hafsaWho is Hafsa, who is 28 on matchDay, with these answers.
func hafsaWho(answers db.Candidate) db.Candidate {
	answers.Gender, answers.FirstName, answers.LastName = "female", answer("Hafsa"), answer("Siddiqui")
	answers.DateOfBirth = bornOn(1998, 1, 1)
	return answers
}

// everythingShown is a choice for the answers that are hidden at first.
var everythingShown = []db.FieldVisibility{
	{Field: "existingChildren", Level: "verified_users"},
	{Field: "movement", Level: "verified_users"},
	{Field: "madhhab", Level: "verified_users"},
}

// asSeen returns a candidate as another verified user may see them.
func asSeen(candidate db.Candidate, choices ...db.FieldVisibility) person {
	one := person{Candidate: candidate}
	one.hidden = profiles.HideAnswers(&one.Candidate, choices, profiles.Viewer{})
	return one
}

func likes(viewer db.Candidate, preferences ...db.Preference) matchable {
	return matchable{Candidate: viewer, preferences: preferences}
}

// expectExplanation compares the texts of the points, each after its result, and the summary.
func expectExplanation(t *testing.T, got explanation, summary string, points ...string) {
	t.Helper()
	var texts []string
	for _, p := range got.Points {
		texts = append(texts, p.Result+": "+p.Text)
	}
	if !slices.Equal(texts, points) {
		t.Errorf("got points\n%s\nwant\n%s", strings.Join(texts, "\n"), strings.Join(points, "\n"))
	}
	if got.Summary != summary {
		t.Errorf("got summary %q, want %q", got.Summary, summary)
	}
}

func TestAnExplanationSaysWhatFitsAndWhatDiffers(t *testing.T) {
	ageRange := between("age", number(25), number(30))
	tests := []struct {
		name    string
		viewer  matchable
		hafsa   db.Candidate
		options map[string][]string
		summary string
		points  []string
	}{
		{
			"AC-1: the age fits and the country does not",
			likes(db.Candidate{}, ageRange, prefers("country", "PK")), db.Candidate{Country: answer("GB")}, nil, agreeOnSome,
			[]string{
				"match: Hafsa is 28, which is in the age range you prefer.",
				"different: Hafsa lives in the United Kingdom rather than Pakistan.",
			},
		},
		{
			"AC-2: she is flexible about living arrangements",
			likes(db.Candidate{LivingArrangement: answer("with_my_family")}, prefers("livingArrangement")),
			db.Candidate{LivingArrangement: answer("flexible")}, nil, agreeOnAll,
			[]string{"match: Hafsa is flexible about living arrangements, which fits what you prefer."},
		},
		{
			"AC-3: worth discussing",
			likes(db.Candidate{LivingArrangement: answer("separate_home")}, prefers("livingArrangement")),
			db.Candidate{LivingArrangement: answer("with_partners_family")}, nil, neutral,
			[]string{"discuss: You prefer a separate home, and Hafsa would live with your family. This is worth talking about."},
		},
		{
			"AC-4: matches, then things to discuss, then differences, also for Mandatory ones",
			likes(db.Candidate{FamilyRole: answer("family_input"), FutureChildren: answer("want")},
				prefers("smoking", "never"), prefers("familyRole"), mandatory(prefers("sect", "sunni")), ageRange, prefers("futureChildren")),
			db.Candidate{
				Smoking: answer("regularly"), FamilyRole: answer("independent"), Sect: answer("sunni"), FutureChildren: answer("want"),
			}, nil, agreeOnMost,
			[]string{
				"match: Hafsa is Sunni, which fits what you prefer.",
				"match: Hafsa is 28, which is in the age range you prefer.",
				"match: Hafsa wants children, which fits what you prefer.",
				"discuss: You decide about marriage with family input, and Hafsa decides about marriage independently. This is worth talking about.",
				"different: Hafsa smokes regularly, which is different from what you prefer.",
			},
		},
		{"AC-8: no preferences", likes(db.Candidate{}), db.Candidate{Sect: answer("sunni")}, nil, neutral, nil},
		{
			"several accepted countries",
			likes(db.Candidate{}, prefers("country", "PK", "AE", "NL")), db.Candidate{Country: answer("GB")}, nil, neutral,
			[]string{"different: Hafsa lives in the United Kingdom rather than Pakistan, the United Arab Emirates or the Netherlands."},
		},
		{
			"too many accepted countries to name",
			likes(db.Candidate{}, prefers("country", "PK", "AE", "NL", "US")), db.Candidate{Country: answer("GB")}, nil, neutral,
			[]string{"different: Hafsa lives in the United Kingdom, which is different from what you prefer."},
		},
		{
			"a city, and a whole country in the list of cities",
			likes(db.Candidate{}, prefers("city", "pakistan-id")), db.Candidate{CityID: karachi},
			map[string][]string{"city": {karachi.String(), "pakistan-id"}}, agreeOnAll,
			[]string{"match: Hafsa lives in Karachi, which fits what you prefer."},
		},
		{
			"another city",
			likes(db.Candidate{}, prefers("city", lahore.String(), "pakistan-id")), db.Candidate{CityID: london},
			map[string][]string{"city": {"other-city-id"}}, neutral,
			[]string{"different: Hafsa lives in a city that is not on our list rather than Lahore or Pakistan."},
		},
		{
			"options with the one above them, and languages",
			likes(db.Candidate{}, prefers("fieldOfStudy", "engineering-id"), prefers("educationLevel", "masters-id"),
				prefers("language", "urdu-id", "arabic-id", "english-id"), prefers("profession", "civil-id")),
			db.Candidate{},
			map[string][]string{
				"fieldOfStudy": {"civil-id", "engineering-id"}, "educationLevel": {"masters-id"},
				"language": {"english-id", "urdu-id"}, "profession": {"teacher-id", "education-id"},
			}, agreeOnMost,
			[]string{
				"match: Hafsa's field of study is Civil (Engineering), which fits what you prefer.",
				"match: Hafsa's education level is Master's, which fits what you prefer.",
				"match: Hafsa speaks Urdu and English, which fits what you prefer.",
				"different: Hafsa's profession is Lecturer (Education), which is different from what you prefer.",
			},
		},
		{
			"no accepted language",
			likes(db.Candidate{}, prefers("language", "arabic-id")), db.Candidate{},
			map[string][]string{"language": {"urdu-id"}}, neutral,
			[]string{"different: Hafsa's profile does not list a language that you prefer."},
		},
		{
			"relocation in the same city",
			likes(db.Candidate{Relocation: answer("willing"), Country: answer("PK"), CityID: lahore}, prefers("relocation")),
			db.Candidate{Relocation: answer("willing"), Country: answer("PK"), CityID: lahore}, nil, agreeOnAll,
			[]string{"match: You and Hafsa live in the same city, so nobody has to relocate."},
		},
		{
			"both are willing, but not to each other's country",
			likes(db.Candidate{Relocation: answer("willing"), Country: answer("PK"), CityID: lahore, RelocationCountries: []string{"AE"}}, prefers("relocation")),
			db.Candidate{Relocation: answer("willing"), Country: answer("GB"), CityID: london}, nil, neutral,
			[]string{"different: You and Hafsa live in different countries, and the countries chosen for relocation do not fit together."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := explain(tt.viewer, asSeen(hafsaWho(tt.hafsa), everythingShown...), tt.options, optionNames, matchDay)
			expectExplanation(t, got, tt.summary, tt.points...)
		})
	}

	// The apps must never receive null for the list.
	text, _ := json.Marshal(explain(likes(db.Candidate{}), asSeen(hafsaWho(db.Candidate{})), nil, nil, matchDay))
	if want := `{"points":[],"summary":"` + neutral + `"}`; string(text) != want {
		t.Errorf("got %s, want %s", text, want)
	}
}

func TestAnExplanationNeverUsesWhatTheViewerMayNotKnow(t *testing.T) {
	hide := func(field string) db.FieldVisibility { return db.FieldVisibility{Field: field, Level: "only_me"} }
	sunni := db.Candidate{Sect: answer("sunni")}

	t.Run("AC-1, AC-7: a hidden answer, whether it matches or not", func(t *testing.T) {
		for _, wish := range []string{"sunni", "shia"} {
			got := explain(likes(db.Candidate{}, prefers("sect", wish)), asSeen(hafsaWho(sunni), hide("sect")), nil, nil, matchDay)
			expectExplanation(t, got, neutral)
		}
	})
	t.Run("AC-2: no answer, or prefer not to say", func(t *testing.T) {
		for _, hers := range []db.Candidate{{}, {Sect: answer("prefer_not_to_say")}} {
			got := explain(likes(db.Candidate{}, prefers("sect", "sunni")), asSeen(hafsaWho(hers)), nil, nil, matchDay)
			expectExplanation(t, got, neutral)
		}
	})
	t.Run("AC-4: her Mandatory preferences", func(t *testing.T) {
		ali := likes(db.Candidate{LivingArrangement: answer("separate_home")}, prefers("livingArrangement"))
		hafsa := asSeen(hafsaWho(db.Candidate{LivingArrangement: answer("with_partners_family")}))
		// explain gets a person, which has no preferences, so hers can't change a sentence.
		expectExplanation(t, explain(ali, hafsa, nil, nil, matchDay), neutral,
			"discuss: You prefer a separate home, and Hafsa would live with your family. This is worth talking about.")
	})
	t.Run("AC-5: he does not accept children", func(t *testing.T) {
		hafsa := likes(db.Candidate{HasChildren: yesNo(true), AcceptPartnerWithChildren: answer("open")}, prefers("existingChildren"), prefers("sect", "sunni"))
		ali := db.Candidate{Gender: "male", FirstName: answer("Ali"), DateOfBirth: bornOn(1995, 1, 1), HasChildren: yesNo(false), Sect: answer("sunni")}
		var texts []string
		for _, accepts := range []string{"no", "yes"} {
			ali.AcceptPartnerWithChildren = answer(accepts)
			text, _ := json.Marshal(explain(hafsa, asSeen(ali, everythingShown...), nil, nil, matchDay))
			texts = append(texts, string(text))
		}
		if texts[0] != texts[1] || !strings.Contains(texts[0], "Ali has no children") {
			t.Errorf("got %q", texts)
		}
	})
	t.Run("relocation without her residence", func(t *testing.T) {
		ali := likes(db.Candidate{Relocation: answer("willing"), Country: answer("PK"), CityID: lahore, RelocationCountries: []string{"PK"}}, prefers("relocation"))
		for _, city := range []pgtype.UUID{lahore, karachi} {
			hers := db.Candidate{Relocation: answer("willing"), Country: answer("PK"), CityID: city}
			expectExplanation(t, explain(ali, asSeen(hafsaWho(hers), hide("residence")), nil, nil, matchDay), neutral)
		}
	})
	t.Run("AC-8: the surname", func(t *testing.T) {
		got := explain(likes(db.Candidate{}, prefers("sect", "sunni")), asSeen(hafsaWho(sunni)), nil, nil, matchDay)
		expectExplanation(t, got, agreeOnAll, "match: Hafsa is Sunni, which fits what you prefer.")
	})
}

// questions are all preference fields, with what decides who sees the answer, the answers
// that the other person can give, and the viewer's own answers if both are compared.
var questions = []struct {
	field, visibility string
	answers           []string
	give              func(c *db.Candidate, text string)
	own               []string
	giveOwn           func(c *db.Candidate, text string)
}{
	{"age", "", []string{"28"}, func(*db.Candidate, string) {}, nil, nil},
	{"heightCm", "height", []string{"163"}, func(c *db.Candidate, _ string) { c.HeightCm = number(163) }, nil, nil},
	{"maritalStatus", "maritalStatus", []string{"never_married", "divorced", "widowed", "annulled", "divorce_in_progress"}, func(c *db.Candidate, text string) { c.MaritalStatus = answer(text) }, nil, nil},
	{"sect", "sect", []string{"sunni", "shia", "just_muslim", "other"}, func(c *db.Candidate, text string) { c.Sect = answer(text) }, nil, nil},
	{"movement", "movement", []string{"deobandi", "barelvi", "ahl_e_hadith_salafi", "twelver", "ismaili", "bohra", "other"}, func(c *db.Candidate, text string) { c.Movement = answer(text) }, nil, nil},
	{"madhhab", "madhhab", []string{"hanafi", "shafii", "maliki", "hanbali", "jafari", "other"}, func(c *db.Candidate, text string) { c.Madhhab = answer(text) }, nil, nil},
	{"practice", "practice", []string{"very_practising", "practising", "moderately_practising", "not_practising"}, func(c *db.Candidate, text string) { c.Practice = answer(text) }, nil, nil},
	{"prayer", "prayer", []string{"always", "usually", "sometimes", "rarely"}, func(c *db.Candidate, text string) { c.Prayer = answer(text) }, nil, nil},
	{"hijab", "hijab", []string{"hijab", "niqab", "neither"}, func(c *db.Candidate, text string) { c.Hijab = answer(text) }, nil, nil},
	{"beard", "beard", []string{"true", "false"}, func(c *db.Candidate, text string) { c.Beard = yesNo(text == "true") }, nil, nil},
	{"halalDiet", "halalDiet", []string{"strictly_halal", "mostly", "not_particular"}, func(c *db.Candidate, text string) { c.HalalDiet = answer(text) }, nil, nil},
	{"revert", "revert", []string{"true", "false"}, func(c *db.Candidate, text string) { c.Revert = yesNo(text == "true") }, nil, nil},
	{"smoking", "smoking", []string{"never", "occasionally", "regularly", "trying_to_quit"}, func(c *db.Candidate, text string) { c.Smoking = answer(text) }, nil, nil},
	{"country", "residence", []string{"PK", "GB"}, func(c *db.Candidate, text string) { c.Country = answer(text) }, nil, nil},
	{"nationality", "nationalities", []string{"PK", "GB"}, func(c *db.Candidate, text string) { c.Nationalities = []string{text} }, nil, nil},
	// The answers from a list are not in the candidate, but in the options.
	{"city", "residence", []string{lahore.String()}, nil, nil, nil},
	{"educationLevel", "education", []string{"masters-id"}, nil, nil, nil},
	{"fieldOfStudy", "education", []string{"civil-id"}, nil, nil, nil},
	{"profession", "profession", []string{"teacher-id"}, nil, nil, nil},
	{"language", "languages", []string{"urdu-id"}, nil, nil, nil},
	{
		"livingArrangement", "livingArrangement",
		[]string{"separate_home", "with_my_family", "with_partners_family", "flexible"}, func(c *db.Candidate, text string) { c.LivingArrangement = answer(text) },
		[]string{"separate_home", "with_my_family", "with_partners_family", "flexible"}, func(c *db.Candidate, text string) { c.LivingArrangement = answer(text) },
	},
	{ // Lahore for the viewer and Karachi for the other person
		"relocation", "relocation",
		[]string{"willing", "partner_must_relocate", "either", "open_to_discussing"}, func(c *db.Candidate, text string) {
			c.Relocation, c.Country, c.CityID = answer(text), answer("PK"), karachi
		},
		[]string{"willing", "partner_must_relocate", "either", "open_to_discussing"}, func(c *db.Candidate, text string) {
			c.Relocation, c.Country, c.CityID = answer(text), answer("PK"), lahore
		},
	},
	{
		"futureChildren", "futureChildren",
		[]string{"want", "dont_want", "open"}, func(c *db.Candidate, text string) { c.FutureChildren = answer(text) },
		[]string{"want", "dont_want", "open"}, func(c *db.Candidate, text string) { c.FutureChildren = answer(text) },
	},
	{
		"existingChildren", "existingChildren",
		[]string{"true", "false"}, func(c *db.Candidate, text string) { c.HasChildren = yesNo(text == "true") },
		[]string{"yes", "no", "open"}, func(c *db.Candidate, text string) { c.AcceptPartnerWithChildren = answer(text) },
	},
	{
		"partnerCareer", "careerPlan",
		[]string{"continue_working", "flexible", "plan_to_stop", "not_working"}, func(c *db.Candidate, text string) { c.CareerPlan = answer(text) },
		[]string{"continue", "flexible", "no_preference", "prefer_not_working"}, func(c *db.Candidate, text string) { c.PartnerCareer = answer(text) },
	},
	{
		"familyRole", "familyRole",
		[]string{"independent", "family_input", "joint_decision", "family_leads"}, func(c *db.Candidate, text string) { c.FamilyRole = answer(text) },
		[]string{"independent", "family_input", "joint_decision", "family_leads"}, func(c *db.Candidate, text string) { c.FamilyRole = answer(text) },
	},
	{
		"marriageTimeline", "marriageTimeline",
		[]string{"within_6_months", "6_to_12_months", "1_to_2_years", "not_sure"}, func(c *db.Candidate, text string) { c.MarriageTimeline = answer(text) },
		[]string{"within_6_months", "6_to_12_months", "1_to_2_years", "not_sure"}, func(c *db.Candidate, text string) { c.MarriageTimeline = answer(text) },
	},
}

// To read all sentences: go test -v -run TestEverySentence ./internal/matching
func TestEverySentence(t *testing.T) {
	forbidden := regexp.MustCompile(`(?i)%|perfect|score|happy|happily|guarantee|siddiqui|mandatory|[{}_]|  | [,.]|\(\)`)
	resultNames := map[fit]string{compatible: "match", worthDiscussing: "discuss", conflict: "different"}
	tested := map[string]bool{}

	for _, q := range questions {
		tested[q.field] = true
		// Without own answers, one wish that the answer meets and one that it doesn't.
		wishes := []db.Preference{prefers(q.field, q.answers...), prefers(q.field, "arabic-id")}
		switch q.field {
		case "age", "heightCm":
			wishes = []db.Preference{between(q.field, number(20), number(200)), between(q.field, number(200), number(210))}
		case "country", "nationality":
			wishes[1] = prefers(q.field, "US")
		case "city":
			wishes[1] = prefers(q.field, karachi.String())
		}
		owns := q.own
		if owns == nil {
			owns = []string{""}
		} else {
			wishes = []db.Preference{prefers(q.field)}
		}
		for _, own := range owns {
			for _, hers := range q.answers {
				for _, wish := range wishes {
					var ali, hafsa db.Candidate
					var options map[string][]string
					if q.giveOwn != nil {
						q.giveOwn(&ali, own)
					}
					if q.give != nil {
						q.give(&hafsa, hers)
					} else {
						options = map[string][]string{q.field: {hers}}
					}
					hafsa = hafsaWho(hafsa)
					viewer := likes(ali, wish)
					want := resultNames[compare(viewer, matchable{Candidate: hafsa, options: options}, wish, matchDay).fit]
					got := explain(viewer, asSeen(hafsa, everythingShown...), options, optionNames, matchDay)
					if len(got.Points) != 1 || got.Points[0].Field != q.field || got.Points[0].Result != want {
						t.Errorf("%s, %q with %q: got %+v, want one %q", q.field, own, hers, got.Points, want)
						continue
					}
					text := got.Points[0].Text
					t.Logf("%s: %s", want, text)
					if !strings.Contains(text, "Hafsa") || !strings.HasSuffix(text, ".") || forbidden.MatchString(text) ||
						strings.HasPrefix(text, ",") || strings.Contains(text, "Hafsa,") || strings.Contains(text, "Hafsa.") {
						t.Errorf("%s, %q with %q: wrong sentence %q", q.field, own, hers, text)
					}
				}
			}
		}
	}
	for _, summary := range []string{agreeOnAll, agreeOnMost, agreeOnSome, neutral} {
		t.Log("summary: " + summary)
		if forbidden.MatchString(summary) {
			t.Errorf("wrong summary %q", summary)
		}
	}
	for _, field := range allPreferenceFields(t) {
		if !tested[field] {
			t.Errorf("add %q to the questions", field)
		}
	}
}

// Whatever a hidden answer is, the viewer reads exactly the same (FR-AI-032).
func TestAHiddenAnswerNeverChangesTheExplanation(t *testing.T) {
	for _, hidden := range questions {
		if hidden.visibility == "" { // everybody sees the age
			continue
		}
		t.Run(hidden.field, func(t *testing.T) {
			seen := map[string]bool{}
			for _, hers := range append([]string{""}, hidden.answers...) { // "" is no answer
				// Hafsa and Ali answer everything, and Ali has a preference about everything.
				var ali, hafsa db.Candidate
				var preferences []db.Preference
				options := map[string][]string{}
				for _, q := range questions {
					text := q.answers[0]
					if q.field == hidden.field {
						text = hers
					}
					if q.give == nil && text != "" {
						options[q.field] = []string{text}
					} else if q.give != nil && text != "" {
						q.give(&hafsa, text)
					}
					if q.giveOwn != nil {
						q.giveOwn(&ali, q.own[0])
					}
					if q.field == "age" || q.field == "heightCm" {
						preferences = append(preferences, between(q.field, number(20), number(200)))
					} else {
						preferences = append(preferences, prefers(q.field, q.answers[0]))
					}
				}
				if hidden.give != nil && hers != "" { // relocation has set the country too
					hidden.give(&hafsa, hers)
				}
				choices := append(slices.Clone(everythingShown), db.FieldVisibility{Field: hidden.visibility, Level: "only_me"})
				got := explain(likes(ali, preferences...), asSeen(hafsaWho(hafsa), choices...), options, optionNames, matchDay)
				if len(got.Points) < 20 {
					t.Errorf("only %d points", len(got.Points))
				}
				for _, p := range got.Points {
					if p.Field == hidden.field {
						t.Errorf("hidden, but got %q", p.Text)
					}
				}
				text, _ := json.Marshal(got)
				seen[string(text)] = true
			}
			if len(seen) != 1 {
				t.Errorf("the hidden answer gives %d different explanations", len(seen))
			}
		})
	}
}
