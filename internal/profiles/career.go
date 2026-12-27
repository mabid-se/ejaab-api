package profiles

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// readCareerAndLifestyle is this section as the apps see it.
func readCareerAndLifestyle(candidate db.Candidate) map[string]any {
	return map[string]any{
		"careerPlan": candidate.CareerPlan, "partnerCareer": candidate.PartnerCareer,
		"marriageTimeline": candidate.MarriageTimeline, "revert": candidate.Revert, "smoking": candidate.Smoking,
	}
}

// smokingAnswers are the answers to choose from. The database has the same list,
// and preferences use it too.
var smokingAnswers = []string{"never", "occasionally", "regularly", "trying_to_quit"}

// SetCareerAndLifestyle answers PUT /api/v1/profile/career-and-lifestyle.
func SetCareerAndLifestyle(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// An answer that is left out or null becomes "" here, and empty for revert,
		// so no answer is not the same as false.
		var body struct {
			CareerPlan, PartnerCareer, MarriageTimeline, Smoking string
			Revert                                               pgtype.Bool
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			careerPlan, err := oneOf("careerPlan", body.CareerPlan,
				"continue_working", "flexible", "plan_to_stop", "not_working")
			if err != nil {
				return err
			}
			partnerCareer, err := oneOf("partnerCareer", body.PartnerCareer,
				"continue", "flexible", "prefer_not_working", "no_preference")
			if err != nil {
				return err
			}
			marriageTimeline, err := oneOf("marriageTimeline", body.MarriageTimeline,
				"within_6_months", "6_to_12_months", "1_to_2_years", "not_sure")
			if err != nil {
				return err
			}
			smoking, err := oneOf("smoking", body.Smoking, smokingAnswers...)
			if err != nil {
				return err
			}
			err = db.New(tx).SaveCareerAndLifestyle(ctx, db.SaveCareerAndLifestyleParams{
				ID: candidate.ID, CareerPlan: careerPlan, PartnerCareer: partnerCareer,
				MarriageTimeline: marriageTimeline, Revert: body.Revert, Smoking: smoking,
			})
			if err != nil {
				return err
			}
			return removeUnanswered(ctx, tx, candidate.ID, map[string]pgtype.Text{
				"partnerCareer": partnerCareer, "marriageTimeline": marriageTimeline,
			})
		})
	}
}
