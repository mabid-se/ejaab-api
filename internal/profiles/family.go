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

// readFamilyAndRelocation is this section as the apps see it.
func readFamilyAndRelocation(candidate db.Candidate) map[string]any {
	return map[string]any{
		"familyRole": candidate.FamilyRole, "livingArrangement": candidate.LivingArrangement,
		"relocation": candidate.Relocation, "relocationCountries": candidate.RelocationCountries,
	}
}

// SetFamilyAndRelocation answers PUT /api/v1/profile/family-and-relocation.
func SetFamilyAndRelocation(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// An answer that is left out or null becomes "" here, or nil for the countries.
		var body struct {
			FamilyRole, LivingArrangement, Relocation string
			RelocationCountries                       []string
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			familyRole, err := oneOf("familyRole", body.FamilyRole,
				"independent", "family_input", "joint_decision", "family_leads")
			if err != nil {
				return err
			}
			livingArrangement, err := oneOf("livingArrangement", body.LivingArrangement,
				"separate_home", "with_my_family", "with_partners_family", "flexible")
			if err != nil {
				return err
			}
			relocation, err := oneOf("relocation", body.Relocation,
				"willing", "partner_must_relocate", "either", "open_to_discussing")
			if err != nil {
				return err
			}
			countryCodes := body.RelocationCountries
			if countryCodes == nil {
				countryCodes = []string{} // nil would be saved as NULL, which the column refuses
			}
			if len(countryCodes) > 20 || !areCountries(countryCodes) || (len(countryCodes) > 0 && !relocation.Valid) {
				return wrongAnswer{"relocationCountries", "Please answer the relocation question and choose up to 20 countries."}
			}
			err = db.New(tx).SaveFamilyAndRelocation(ctx, db.SaveFamilyAndRelocationParams{
				ID: candidate.ID, FamilyRole: familyRole, LivingArrangement: livingArrangement,
				Relocation: relocation, RelocationCountries: countryCodes,
			})
			if err != nil {
				return err
			}
			return removeUnanswered(ctx, tx, candidate.ID, map[string]pgtype.Text{
				"familyRole": familyRole, "livingArrangement": livingArrangement, "relocation": relocation,
			})
		})
	}
}
