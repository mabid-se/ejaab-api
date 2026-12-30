package matching

import (
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// explanation says in words how someone suits the viewer (DEC-009). It is made when the
// viewer opens it. Never store or log it.
type explanation struct {
	Points  []point `json:"points"`
	Summary string  `json:"summary"`
}

// point is one sentence, about one preference of the viewer.
type point struct {
	Result string `json:"result"` // match, discuss or different
	Field  string `json:"field"`
	Text   string `json:"text"`
}

// neededFields are the fields of the privacy settings that the viewer must see for these
// preferences. For all others the hidden answer is already empty in a person. Relocation is
// here because its sentence also says something about where the other person lives.
var neededFields = map[string]string{
	"city": "residence", "educationLevel": "education", "fieldOfStudy": "education",
	"profession": "profession", "language": "languages", "relocation": "residence",
}

// explain compares the other person with all preferences of the viewer. options has what
// that person chose from the lists, as in matchable, and names has the name of those options
// and of the ones that the viewer prefers, by ID.
//
// It uses only what the viewer may see (FR-AI-032): a hidden answer, no answer and "Prefer
// not to say" are all left out in the same way. A person has no preferences, so those of
// the other person can't change a sentence either.
func explain(viewer matchable, other person, options map[string][]string, names map[string]string, today time.Time) explanation {
	shown := matchable{Candidate: other.Candidate, options: options}
	pointsOf := map[fit][]point{}
	for _, preference := range viewer.preferences {
		if other.hidden[neededFields[preference.Field]] ||
			slices.Contains(shown.answersTo(preference.Field), "prefer_not_to_say") {
			continue
		}
		result := compare(viewer, shown, preference, today)
		if result.notAnswered {
			continue
		}
		pointsOf[result.fit] = append(pointsOf[result.fit], point{
			Result: resultWords[result.fit], Field: preference.Field,
			Text: sentenceFor(result.fit, viewer, shown, preference, names, today),
		})
	}
	points := []point{} // not nil, so the apps never receive null
	for _, result := range []fit{compatible, worthDiscussing, conflict} {
		points = append(points, pointsOf[result]...)
	}
	return explanation{Points: points, Summary: summaryOf(len(pointsOf[compatible]), len(points))}
}

// missedPreference is the one Mandatory preference that a close match misses.
type missedPreference struct {
	Field pgtype.Text `json:"field"` // null when the viewer may not know which one
	Text  string      `json:"text"`
}

// missedIn takes the sentence about the missed field from the explanation, which has only
// what the viewer may see. So a hidden answer and no answer look the same here too.
func missedIn(explained explanation, field string) missedPreference {
	for _, point := range explained.Points {
		if point.Field == field && point.Result == resultWords[conflict] {
			return missedPreference{
				Field: pgtype.Text{String: field, Valid: true},
				// Only the sentences about a country or a city have these words.
				Text: strings.Replace(point.Text, " rather than ", ", not in ", 1),
			}
		}
	}
	return missedPreference{Text: "One of your Mandatory preferences is not met."}
}

var resultWords = map[fit]string{compatible: "match", worthDiscussing: "discuss", conflict: "different"}

// summaryOf chooses the last sentence from the points that the viewer reads. So it can't
// hint at a point that was left out.
func summaryOf(matches, points int) string {
	switch {
	case matches == 0:
		return summaryNeutral
	case matches == points:
		return summaryAll
	case matches*2 > points:
		return summaryMost
	default:
		return summarySome
	}
}
