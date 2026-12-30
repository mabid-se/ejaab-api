package matching

import "time"

// mandatoryMisses says which Mandatory preferences two people fail, by field (DEC-008).
// Never show or log the misses of the other person: they would reveal a dealbreaker.
type mandatoryMisses struct {
	first  []string // the first person's preferences that the second one fails
	second []string // the second person's preferences that the first one fails
}

// checkMandatory compares two people in both directions.
func checkMandatory(first, second matchable, today time.Time) mandatoryMisses {
	return mandatoryMisses{
		first:  missedMandatory(first, second, today),
		second: missedMandatory(second, first, today),
	}
}

// pass says whether each person passes all the Mandatory preferences of the other.
func (m mandatoryMisses) pass() bool {
	return len(m.first) == 0 && len(m.second) == 0
}

// missedMandatory returns the viewer's Mandatory preferences that the other person fails.
// "Worth discussing" is not a fail (DEC-039), but a question without an answer is.
func missedMandatory(viewer, other matchable, today time.Time) []string {
	var missed []string
	for _, preference := range viewer.preferences {
		if preference.Level == "mandatory" && compare(viewer, other, preference, today).fit == conflict {
			missed = append(missed, preference.Field)
		}
	}
	return missed
}
