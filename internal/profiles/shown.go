package profiles

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// Viewer is what another verified user is to a candidate.
type Viewer struct {
	Selected  bool // on the candidate's list of selected users
	Connected bool // they accepted an invitation, whoever sent it
}

// MaySee says whether this viewer may see something with this level. Every card, profile
// and photo asks this, so the rule is only here.
func (v Viewer) MaySee(level string) bool {
	switch level {
	case "verified_users":
		return true
	case "accepted_connections":
		return v.Connected
	case "selected_users":
		return v.Selected
	}
	return false // only_me
}

// HideAnswers empties what this candidate hides from a viewer, so a hidden answer looks
// just like one that was never given. chosen are the levels that this candidate chose. It
// also returns the fields that are hidden, for answers that are kept in other tables.
func HideAnswers(candidate *db.Candidate, chosen []db.FieldVisibility, viewer Viewer) (hidden map[string]bool) {
	if candidate.FirstNameOnly && !viewer.Connected {
		candidate.LastName = pgtype.Text{}
	}
	hidden = map[string]bool{}
	for field, level := range fieldLevels(chosen) {
		if !viewer.MaySee(level) {
			hidden[field] = true
			hideAnswer(candidate, field)
		}
	}
	return hidden
}

// hideAnswer empties the answers of one field in defaultFieldLevels.
func hideAnswer(candidate *db.Candidate, field string) {
	var noText pgtype.Text // empty, so null in the JSON
	var noAnswer pgtype.Bool
	var noOption pgtype.UUID
	switch field {
	case "residence":
		candidate.Country, candidate.CityID = noText, noOption
	case "nationalities":
		candidate.Nationalities = []string{} // not nil, so the apps never receive null
	case "origin":
		candidate.Origin = noText
	case "education":
		candidate.EducationLevelID, candidate.FieldOfStudyID = noOption, noOption
	case "profession":
		candidate.ProfessionID, candidate.JobTitle = noOption, noText
	case "languages": // in another table: ReadForOthers leaves them out
	case "height":
		candidate.HeightCm = pgtype.Int4{}
	case "aboutMe":
		candidate.AboutMe = noText
	case "aboutMyFamily":
		candidate.AboutMyFamily = noText
	case "lookingFor":
		candidate.LookingFor = noText
	case "practice":
		candidate.Practice = noText
	case "prayer":
		candidate.Prayer = noText
	case "hijab":
		candidate.Hijab = noText
	case "beard":
		candidate.Beard = noAnswer
	case "halalDiet":
		candidate.HalalDiet = noText
	case "sect":
		candidate.Sect = noText
	case "movement":
		candidate.Movement = noText
	case "madhhab":
		candidate.Madhhab = noText
	case "maritalStatus":
		candidate.MaritalStatus = noText
	case "existingChildren":
		candidate.HasChildren, candidate.ChildrenLiveWithMe = noAnswer, noAnswer
	case "futureChildren":
		candidate.FutureChildren = noText
	case "familyRole":
		candidate.FamilyRole = noText
	case "livingArrangement":
		candidate.LivingArrangement = noText
	case "relocation":
		candidate.Relocation, candidate.RelocationCountries = noText, []string{}
	case "careerPlan":
		candidate.CareerPlan = noText
	case "partnerCareer":
		candidate.PartnerCareer = noText
	case "marriageTimeline":
		candidate.MarriageTimeline = noText
	case "revert":
		candidate.Revert = noAnswer
	case "smoking":
		candidate.Smoking = noText
	}
}

// ReadForOthers returns the sections of a profile for another user. HideAnswers must have
// emptied the candidate, and returned what is hidden.
func ReadForOthers(
	ctx context.Context, queries *db.Queries, candidate db.Candidate, cityName pgtype.Text, hidden map[string]bool,
) (map[string]any, error) {
	sections, err := readSections(ctx, queries, candidate, cityName)
	if err != nil {
		return nil, err
	}
	if hidden["languages"] {
		sections["languagesAndHeight"] = map[string]any{"languages": []any{}, "heightCm": candidate.HeightCm}
	}
	// Nobody else ever learns whether someone accepts a partner with children (DEC-040).
	children := readMaritalStatusAndChildren(candidate)
	delete(children, "acceptPartnerWithChildren")
	sections["maritalStatusAndChildren"] = children
	return sections, nil
}
