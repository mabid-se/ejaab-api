package matching

import (
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

// fit says how well someone suits one preference (DEC-039).
//
// Go idea: iota numbers the constants of a list, from 0. So conflict is what a fit is
// before it gets a value, and a mistake can never make people look compatible.
type fit int

const (
	conflict fit = iota
	worthDiscussing
	compatible
)

// comparison is the result for one preference. It can come from an answer that the other
// person hides, so never show or log it as it is.
type comparison struct {
	fit fit
	// notAnswered is true when the other person did not answer the question.
	notAnswered bool
}

// matchable is a candidate with all that matching needs.
type matchable struct {
	db.Candidate
	// options has what the candidate chose from the lists, by preference field ("city",
	// "language" and so on): the ID of each option, and of the option above it.
	options     map[string][]string
	preferences []db.Preference
}

// The tables of MATCHMAKING_REQUIREMENTS §8 (DEC-184). The first key is the viewer's
// answer, the second the other person's.
type fitTable map[string]map[string]fit

var (
	livingArrangementFits = fitTable{
		"separate_home": {
			"separate_home": compatible, "with_my_family": conflict,
			"with_partners_family": worthDiscussing, "flexible": compatible,
		},
		"with_my_family": {
			"separate_home": conflict, "with_my_family": conflict,
			"with_partners_family": compatible, "flexible": compatible,
		},
		"with_partners_family": {
			"separate_home": worthDiscussing, "with_my_family": compatible,
			"with_partners_family": conflict, "flexible": compatible,
		},
		"flexible": {
			"separate_home": compatible, "with_my_family": compatible,
			"with_partners_family": compatible, "flexible": compatible,
		},
	}
	relocationFits = fitTable{
		"willing": {
			"willing": compatible, "partner_must_relocate": compatible,
			"either": compatible, "open_to_discussing": compatible,
		},
		"partner_must_relocate": {
			"willing": compatible, "partner_must_relocate": conflict,
			"either": compatible, "open_to_discussing": worthDiscussing,
		},
		"either": {
			"willing": compatible, "partner_must_relocate": compatible,
			"either": compatible, "open_to_discussing": compatible,
		},
		"open_to_discussing": {
			"willing": compatible, "partner_must_relocate": worthDiscussing,
			"either": compatible, "open_to_discussing": worthDiscussing,
		},
	}
	futureChildrenFits = fitTable{
		"want":      {"want": compatible, "dont_want": conflict, "open": compatible},
		"dont_want": {"want": conflict, "dont_want": compatible, "open": compatible},
		"open":      {"want": compatible, "dont_want": compatible, "open": compatible},
	}
	// Whether the viewer accepts children, and whether the other person has them.
	existingChildrenFits = fitTable{
		"yes":  {"true": compatible, "false": compatible},
		"no":   {"true": conflict, "false": compatible},
		"open": {"true": compatible, "false": compatible},
	}
	// What the viewer expects, and the other person's own plan.
	careerFits = fitTable{
		"continue": {
			"continue_working": compatible, "flexible": compatible,
			"plan_to_stop": conflict, "not_working": worthDiscussing,
		},
		"flexible": {
			"continue_working": compatible, "flexible": compatible,
			"plan_to_stop": compatible, "not_working": compatible,
		},
		"no_preference": {
			"continue_working": compatible, "flexible": compatible,
			"plan_to_stop": compatible, "not_working": compatible,
		},
		"prefer_not_working": {
			"continue_working": conflict, "flexible": compatible,
			"plan_to_stop": compatible, "not_working": compatible,
		},
	}
	familyRoleFits = fitTable{
		"independent": {
			"independent": compatible, "family_input": worthDiscussing,
			"joint_decision": conflict, "family_leads": conflict,
		},
		"family_input": {
			"independent": worthDiscussing, "family_input": compatible,
			"joint_decision": worthDiscussing, "family_leads": conflict,
		},
		"joint_decision": {
			"independent": conflict, "family_input": worthDiscussing,
			"joint_decision": compatible, "family_leads": worthDiscussing,
		},
		"family_leads": {
			"independent": conflict, "family_input": conflict,
			"joint_decision": worthDiscussing, "family_leads": compatible,
		},
	}
	marriageTimelineFits = fitTable{
		"within_6_months": {
			"within_6_months": compatible, "6_to_12_months": worthDiscussing,
			"1_to_2_years": conflict, "not_sure": worthDiscussing,
		},
		"6_to_12_months": {
			"within_6_months": worthDiscussing, "6_to_12_months": compatible,
			"1_to_2_years": worthDiscussing, "not_sure": worthDiscussing,
		},
		"1_to_2_years": {
			"within_6_months": conflict, "6_to_12_months": worthDiscussing,
			"1_to_2_years": compatible, "not_sure": worthDiscussing,
		},
		"not_sure": {
			"within_6_months": worthDiscussing, "6_to_12_months": worthDiscussing,
			"1_to_2_years": worthDiscussing, "not_sure": worthDiscussing,
		},
	}
)

// compare says how well the other person suits one preference of the viewer. It also uses
// answers that the other person hides.
func compare(viewer, other matchable, preference db.Preference, today time.Time) comparison {
	switch preference.Field {
	case "age":
		age := profiles.AgeOn(today, other.DateOfBirth.Time)
		return compareRange(preference, pgtype.Int4{Int32: int32(age), Valid: true})
	case "heightCm":
		return compareRange(preference, other.HeightCm)
	case "livingArrangement":
		result := livingArrangementFits.compare(viewer.LivingArrangement, other.LivingArrangement)
		if result.fit == worthDiscussing && (preference.Level == "mandatory" || other.isMandatory("livingArrangement")) {
			result.fit = conflict
		}
		return result
	case "relocation":
		return compareRelocation(viewer, other)
	case "futureChildren":
		return futureChildrenFits.compare(viewer.FutureChildren, other.FutureChildren)
	case "existingChildren":
		return existingChildrenFits.compare(viewer.AcceptPartnerWithChildren, yesNoText(other.HasChildren))
	case "partnerCareer":
		return careerFits.compare(viewer.PartnerCareer, other.CareerPlan)
	case "familyRole":
		return familyRoleFits.compare(viewer.FamilyRole, other.FamilyRole)
	case "marriageTimeline":
		return marriageTimelineFits.compare(viewer.MarriageTimeline, other.MarriageTimeline)
	}
	return compareAccepted(preference, other.answersTo(preference.Field))
}

// compareRange says whether a number is in the preferred range. Either side can be empty.
func compareRange(preference db.Preference, number pgtype.Int4) comparison {
	low, high := preference.Minimum, preference.Maximum
	if !number.Valid {
		return comparison{fit: conflict, notAnswered: true}
	}
	if low.Valid && number.Int32 < low.Int32 || high.Valid && number.Int32 > high.Int32 {
		return comparison{fit: conflict}
	}
	return comparison{fit: compatible}
}

// compareAccepted says whether one of the answers is accepted. "Prefer not to say" never is,
// because nobody can choose it as a preference (DEC-070).
func compareAccepted(preference db.Preference, answers []string) comparison {
	if len(answers) == 0 {
		return comparison{fit: conflict, notAnswered: true}
	}
	for _, answer := range answers {
		if slices.Contains(preference.AcceptedValues, answer) {
			return comparison{fit: compatible}
		}
	}
	return comparison{fit: conflict}
}

// answersTo returns this person's answers to a field with accepted values. It is empty when
// they did not answer.
func (m matchable) answersTo(field string) []string {
	var answer pgtype.Text
	switch field {
	case "maritalStatus":
		answer = m.MaritalStatus
	case "sect":
		answer = m.Sect
	case "movement":
		answer = m.Movement
	case "madhhab":
		answer = m.Madhhab
	case "practice":
		answer = m.Practice
	case "prayer":
		answer = m.Prayer
	case "hijab":
		answer = m.Hijab
	case "beard":
		answer = yesNoText(m.Beard)
	case "halalDiet":
		answer = m.HalalDiet
	case "revert":
		answer = yesNoText(m.Revert)
	case "smoking":
		answer = m.Smoking
	case "country":
		answer = m.Country
	case "nationality":
		return m.Nationalities
	default: // the fields with options from a list
		return m.options[field]
	}
	if !answer.Valid {
		return nil
	}
	return []string{answer.String}
}

// compareRelocation says whether the two agree on who moves (DEC-134). It only matters when
// they live in different cities. The countries only matter when someone has to cross a
// border: they are where a person would move to, or accept a partner from.
func compareRelocation(viewer, other matchable) comparison {
	if viewer.CityID.Valid && viewer.CityID == other.CityID {
		return comparison{fit: compatible, notAnswered: !other.Relocation.Valid}
	}
	result := relocationFits.compare(viewer.Relocation, other.Relocation)
	if viewer.Country != other.Country && !(viewer.allowsMoveWith(other) && other.allowsMoveWith(viewer)) {
		result.fit = conflict
	}
	return result
}

// allowsMoveWith says whether this person's countries for relocation include the one where
// the other lives. An empty list means no limit.
func (m matchable) allowsMoveWith(other matchable) bool {
	return len(m.RelocationCountries) == 0 || slices.Contains(m.RelocationCountries, other.Country.String)
}

// compare looks up two answers in the table.
func (t fitTable) compare(viewers, others pgtype.Text) comparison {
	if !others.Valid {
		return comparison{fit: conflict, notAnswered: true}
	}
	return comparison{fit: t[viewers.String][others.String]}
}

// isMandatory says whether this person made a field Mandatory.
func (m matchable) isMandatory(field string) bool {
	return slices.ContainsFunc(m.preferences, func(p db.Preference) bool {
		return p.Field == field && p.Level == "mandatory"
	})
}

// yesNoText writes a yes or no answer as preferences do: "true" or "false".
func yesNoText(answer pgtype.Bool) pgtype.Text {
	return pgtype.Text{String: strconv.FormatBool(answer.Bool), Valid: answer.Valid}
}
