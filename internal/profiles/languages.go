package profiles

import (
	"context"
	"math"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// readLanguagesAndHeight is the languages and height section as the apps see it.
func readLanguagesAndHeight(ctx context.Context, pool *pgxpool.Pool, candidate db.Candidate) (map[string]any, error) {
	rows, err := db.New(pool).ListCandidateLanguages(ctx, candidate.ID)
	if err != nil {
		return nil, err
	}
	languages := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		languages = append(languages, map[string]any{"languageId": row.ID, "name": row.Name, "level": row.Level})
	}
	return map[string]any{"languages": languages, "heightCm": candidate.HeightCm}, nil
}

// languageLevels says how well someone speaks a language. The database has the
// same list.
var languageLevels = []string{"basic", "conversational", "fluent", "native"}

// SetLanguagesAndHeight answers PUT /api/v1/profile/languages-and-height.
func SetLanguagesAndHeight(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			Languages []struct{ LanguageID, Level string }
			// A pointer stays nil when the height is left out or null. It is not a
			// whole number yet, so 163.5 gets the message about the height.
			HeightCm *float64
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			var height pgtype.Int4 // saved as NULL until it gets a value
			if body.HeightCm != nil {
				cm := *body.HeightCm
				if cm < 120 || cm > 230 || cm != math.Trunc(cm) {
					return wrongAnswer{"heightCm", "Please enter a height from 120 to 230 cm."}
				}
				height = pgtype.Int4{Int32: int32(cm), Valid: true}
			}
			wrong := wrongAnswer{"languages", "Please choose up to 10 different languages, each with a level."}
			if len(body.Languages) > 10 {
				return wrong
			}

			queries := db.New(tx)
			old, err := queries.ListCandidateLanguages(ctx, candidate.ID)
			if err != nil {
				return err
			}
			var current []pgtype.UUID
			for _, language := range old {
				current = append(current, language.ID)
			}
			// The new list replaces the old one.
			if err := queries.DeleteCandidateLanguages(ctx, candidate.ID); err != nil {
				return err
			}
			var added []pgtype.UUID
			for _, language := range body.Languages {
				id, _, err := findOption(ctx, tx, "language", language.LanguageID, wrong, current...)
				if err != nil {
					return err
				}
				if slices.Contains(added, id) || !slices.Contains(languageLevels, language.Level) {
					return wrong
				}
				added = append(added, id)
				err = queries.AddCandidateLanguage(ctx, db.AddCandidateLanguageParams{
					CandidateID: candidate.ID, OptionID: id, Level: language.Level,
				})
				if err != nil {
					return err
				}
			}
			return queries.SaveHeight(ctx, db.SaveHeightParams{ID: candidate.ID, HeightCm: height})
		})
	}
}
