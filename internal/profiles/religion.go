package profiles

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// readReligion is the religion section as the apps see it.
func readReligion(candidate db.Candidate) map[string]any {
	return map[string]any{
		"practice": candidate.Practice, "prayer": candidate.Prayer, "hijab": candidate.Hijab, "beard": candidate.Beard,
		"halalDiet": candidate.HalalDiet, "sect": candidate.Sect, "movement": candidate.Movement, "madhhab": candidate.Madhhab,
	}
}

// The answers to choose from. The database has the same lists, and preferences
// use them too.
var (
	practices  = []string{"very_practising", "practising", "moderately_practising", "not_practising", "prefer_not_to_say"}
	prayers    = []string{"always", "usually", "sometimes", "rarely", "prefer_not_to_say"}
	hijabs     = []string{"hijab", "niqab", "neither"}
	halalDiets = []string{"strictly_halal", "mostly", "not_particular"}
	sects      = []string{"sunni", "shia", "just_muslim", "other", "prefer_not_to_say"}
	madhhabs   = []string{"hanafi", "shafii", "maliki", "hanbali", "jafari", "other"}
)

// movements are the ones that fit each sect. Any other sect has none.
var movements = map[string][]string{
	"sunni": {"deobandi", "barelvi", "ahl_e_hadith_salafi", "other"},
	"shia":  {"twelver", "ismaili", "bohra", "other"},
}

// SetReligion answers PUT /api/v1/profile/religion.
func SetReligion(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// An answer that is left out or null becomes "" here. Beard is a pointer,
		// so that no answer (nil) is not the same as false.
		var body struct {
			Practice, Prayer, Hijab, HalalDiet, Sect, Movement, Madhhab string
			Beard                                                       *bool
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveAnswers(w, r, notifier, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			var hijabAnswers []string // stays empty for a man, so any answer is refused
			if candidate.Gender == "female" {
				hijabAnswers = hijabs
			}
			practice, err := oneOf("practice", body.Practice, practices...)
			if err != nil {
				return err
			}
			prayer, err := oneOf("prayer", body.Prayer, prayers...)
			if err != nil {
				return err
			}
			hijab, err := oneOf("hijab", body.Hijab, hijabAnswers...)
			if err != nil {
				return err
			}
			var beard pgtype.Bool // saved as NULL until it gets a value
			if body.Beard != nil {
				if candidate.Gender != "male" {
					return wrongAnswer{"beard", optionProblem}
				}
				beard = pgtype.Bool{Bool: *body.Beard, Valid: true}
			}
			halalDiet, err := oneOf("halalDiet", body.HalalDiet, halalDiets...)
			if err != nil {
				return err
			}
			sect, err := oneOf("sect", body.Sect, sects...)
			if err != nil {
				return err
			}
			if err := checkStillAnswered(candidate, "sect", sect); err != nil {
				return err
			}
			movement, err := oneOf("movement", body.Movement, movements[body.Sect]...)
			if err != nil {
				return err
			}
			madhhab, err := oneOf("madhhab", body.Madhhab, madhhabs...)
			if err != nil {
				return err
			}
			return db.New(tx).SaveReligion(ctx, db.SaveReligionParams{
				ID: candidate.ID, Practice: practice, Prayer: prayer, Hijab: hijab, Beard: beard,
				HalalDiet: halalDiet, Sect: sect, Movement: movement, Madhhab: madhhab,
			})
		})
	}
}

// oneOf checks an answer that must be one of these values. An empty answer is
// saved as NULL. The database has the same lists.
func oneOf(field, answer string, allowed ...string) (pgtype.Text, error) {
	if answer != "" && !slices.Contains(allowed, answer) {
		return pgtype.Text{}, wrongAnswer{field, optionProblem}
	}
	return pgtype.Text{String: answer, Valid: answer != ""}, nil
}
