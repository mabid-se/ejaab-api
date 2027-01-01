package profiles

import (
	"context"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// readTexts is the texts section as the apps see it.
func readTexts(candidate db.Candidate) map[string]any {
	return map[string]any{
		"aboutMe": candidate.AboutMe, "aboutMyFamily": candidate.AboutMyFamily, "lookingFor": candidate.LookingFor,
	}
}

// SetTexts answers PUT /api/v1/profile/texts.
func SetTexts(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// A text that is left out or null becomes "" here.
		var body struct{ AboutMe, AboutMyFamily, LookingFor string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			aboutMe, err := checkText("aboutMe", body.AboutMe)
			if err != nil {
				return err
			}
			aboutMyFamily, err := checkText("aboutMyFamily", body.AboutMyFamily)
			if err != nil {
				return err
			}
			lookingFor, err := checkText("lookingFor", body.LookingFor)
			if err != nil {
				return err
			}
			return db.New(tx).SaveTexts(ctx, db.SaveTextsParams{
				ID: candidate.ID, AboutMe: aboutMe, AboutMyFamily: aboutMyFamily, LookingFor: lookingFor,
			})
		})
	}
}

// checkText cleans one text and checks it. An empty text is saved as NULL.
func checkText(field, text string) (pgtype.Text, error) {
	text = CleanText(text)
	if utf8.RuneCountInString(text) > 1000 { // the database has the same limit
		return pgtype.Text{}, wrongAnswer{field, "Please use up to 1,000 characters."}
	}
	if hasContactDetails(text) {
		return pgtype.Text{}, wrongAnswer{field, contactProblem}
	}
	return pgtype.Text{String: text, Valid: text != ""}, nil
}

// CheckNote cleans the note of an invitation and checks it (DEC-058). An empty note becomes
// NULL. problem is the message for the user, or "" when the note is fine. A demand about caste
// or complexion is refused at once, because no moderator reads a note before it arrives.
func CheckNote(text string) (note pgtype.Text, problem string) {
	text = CleanText(text)
	switch {
	case utf8.RuneCountInString(text) > 300: // the database has the same limit
		return pgtype.Text{}, "Please use up to 300 characters."
	case hasContactDetails(text):
		return pgtype.Text{}, contactProblem
	case len(flagText("note", text)) > 0:
		return pgtype.Text{}, "Please remove demands about caste or complexion."
	}
	return pgtype.Text{String: text, Valid: text != ""}, ""
}

// CleanText removes the spaces around a text and keeps its line breaks. Other
// control characters become spaces, as in cleanLine.
func CleanText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n") // how Windows writes a line break
	return strings.TrimSpace(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' {
			return ' '
		}
		return char
	}, text))
}
