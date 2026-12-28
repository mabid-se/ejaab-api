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

// readMaritalStatusAndChildren is this section as its owner sees it.
// acceptPartnerWithChildren is private: never show it to another user (DEC-040).
func readMaritalStatusAndChildren(candidate db.Candidate) map[string]any {
	return map[string]any{
		"maritalStatus": candidate.MaritalStatus, "hasChildren": candidate.HasChildren,
		"childrenLiveWithMe": candidate.ChildrenLiveWithMe, "futureChildren": candidate.FutureChildren,
		"acceptPartnerWithChildren": candidate.AcceptPartnerWithChildren,
	}
}

// maritalStatuses are the answers to choose from. The database has the same list,
// and preferences use it too.
var maritalStatuses = []string{"never_married", "divorced", "widowed", "annulled", "divorce_in_progress"}

// SetMaritalStatusAndChildren answers PUT /api/v1/profile/marital-status-and-children.
func SetMaritalStatusAndChildren(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// A pgtype.Bool that is left out or null in the JSON is saved as NULL, so
		// no answer is not the same as false.
		var body struct {
			MaritalStatus, FutureChildren, AcceptPartnerWithChildren string
			HasChildren, ChildrenLiveWithMe                          pgtype.Bool
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			maritalStatus, err := oneOf("maritalStatus", body.MaritalStatus, maritalStatuses...)
			if err != nil {
				return err
			}
			if err := checkStillAnswered(candidate, "maritalStatus", maritalStatus); err != nil {
				return err
			}
			// Bool is also false when has children is not answered.
			if body.ChildrenLiveWithMe.Valid && !body.HasChildren.Bool {
				return wrongAnswer{"childrenLiveWithMe", "Please first say that you have children."}
			}
			futureChildren, err := oneOf("futureChildren", body.FutureChildren, "want", "dont_want", "open")
			if err != nil {
				return err
			}
			acceptPartner, err := oneOf("acceptPartnerWithChildren", body.AcceptPartnerWithChildren, "yes", "no", "open")
			if err != nil {
				return err
			}
			err = db.New(tx).SaveMaritalStatusAndChildren(ctx, db.SaveMaritalStatusAndChildrenParams{
				ID: candidate.ID, MaritalStatus: maritalStatus, HasChildren: body.HasChildren,
				ChildrenLiveWithMe: body.ChildrenLiveWithMe, FutureChildren: futureChildren,
				AcceptPartnerWithChildren: acceptPartner,
			})
			if err != nil {
				return err
			}
			return removeUnanswered(ctx, tx, candidate.ID, map[string]pgtype.Text{
				"futureChildren": futureChildren, "existingChildren": acceptPartner,
			})
		})
	}
}
