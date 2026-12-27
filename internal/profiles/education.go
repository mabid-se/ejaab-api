package profiles

import (
	"context"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// readEducationAndWork is the education and work section as the apps see it.
func readEducationAndWork(ctx context.Context, pool *pgxpool.Pool, candidate db.Candidate) (map[string]any, error) {
	rows, err := db.New(pool).ListChosenOptions(ctx,
		[]pgtype.UUID{candidate.EducationLevelID, candidate.FieldOfStudyID, candidate.ProfessionID})
	if err != nil {
		return nil, err
	}
	chosen := map[pgtype.UUID]any{} // an answer that is not in here becomes null in the JSON
	for _, row := range rows {
		parentName := pgtype.Text{String: row.ParentName, Valid: row.ParentName != ""} // '' becomes null
		chosen[row.ID] = map[string]any{"id": row.ID, "name": row.Name, "parentName": parentName}
	}
	return map[string]any{
		"educationLevel": chosen[candidate.EducationLevelID],
		"fieldOfStudy":   chosen[candidate.FieldOfStudyID],
		"profession":     chosen[candidate.ProfessionID],
		"jobTitle":       candidate.JobTitle,
	}, nil
}

// SetEducationAndWork answers PUT /api/v1/profile/education-and-work.
func SetEducationAndWork(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// An answer that is left out or null becomes "" here.
		var body struct{ EducationLevelID, FieldOfStudyID, ProfessionID, JobTitle string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			level, err := optionalOption(ctx, tx, "education_level", "educationLevelId", body.EducationLevelID, candidate.EducationLevelID)
			if err != nil {
				return err
			}
			field, err := optionalOption(ctx, tx, "field_of_study", "fieldOfStudyId", body.FieldOfStudyID, candidate.FieldOfStudyID)
			if err != nil {
				return err
			}
			profession, err := optionalOption(ctx, tx, "profession", "professionId", body.ProfessionID, candidate.ProfessionID)
			if err != nil {
				return err
			}
			jobTitle := cleanLine(body.JobTitle)
			if utf8.RuneCountInString(jobTitle) > 80 {
				return wrongAnswer{"jobTitle", "Please use up to 80 characters."}
			}
			if hasContactDetails(jobTitle) {
				return wrongAnswer{"jobTitle", "Please remove contact details, such as phone numbers, emails and links."}
			}
			return db.New(tx).SaveEducationAndWork(ctx, db.SaveEducationAndWorkParams{
				ID:               candidate.ID,
				EducationLevelID: level,
				FieldOfStudyID:   field,
				ProfessionID:     profession,
				JobTitle:         pgtype.Text{String: jobTitle, Valid: jobTitle != ""},
			})
		})
	}
}

// optionalOption finds the option chosen for an answer that can also be empty.
func optionalOption(ctx context.Context, tx pgx.Tx, list, field, text string, current pgtype.UUID) (pgtype.UUID, error) {
	if text == "" {
		return pgtype.UUID{}, nil // saved as NULL
	}
	id, _, err := findOption(ctx, tx, list, text, wrongAnswer{field, "Please choose one of the options."}, current)
	return id, err
}

// cleanLine makes a text one line, without spaces around it. Control characters,
// such as line breaks, become spaces: Postgres can't even save one of them.
func cleanLine(text string) string {
	// Go idea: strings.Map calls this function for every character, and puts what
	// it returns in the new text.
	return strings.TrimSpace(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}
		return char
	}, text))
}
