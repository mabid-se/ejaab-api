package matching

import "time"

// matchScore says how much of what the viewer prefers the other person has (DEC-121). It
// stays a fraction, so nothing is rounded. Never show, store or log it (DEC-009).
type matchScore struct {
	halves int // 2 for each preference that is Compatible, 1 for Worth discussing
	items  int // how many Preferred items the viewer has
}

// scoreFor counts only the viewer's Preferred items: Mandatory ones are checked apart.
func scoreFor(viewer, other matchable, today time.Time) matchScore {
	var score matchScore
	for _, preference := range viewer.preferences {
		if preference.Level != "preferred" {
			continue
		}
		score.items++
		switch compare(viewer, other, preference, today).fit {
		case compatible:
			score.halves += 2
		case worthDiscussing:
			score.halves++
		}
	}
	return score
}

// reaches says whether the score is at least the minimum, a percentage from 0 to 100.
// Without Preferred items both sides are 0, so everyone is enough.
func (s matchScore) reaches(minimum int) bool {
	return s.halves*100 >= minimum*s.items*2
}
