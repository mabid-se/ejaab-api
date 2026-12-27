package profiles

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// residence returns the country where a candidate lives. Until the basics are
// saved, it is the country from sign-up.
func residence(candidate db.Candidate, signUpCountry pgtype.Text) pgtype.Text {
	if !candidate.FirstName.Valid {
		return signUpCountry
	}
	return candidate.Country
}

// readBasics is the basics section as the apps see it. It has the age, never the
// date of birth.
func readBasics(candidate db.Candidate, cityName pgtype.Text) map[string]any {
	var city any // stays null in the JSON until a city is chosen
	if candidate.CityID.Valid {
		city = map[string]any{"id": candidate.CityID, "name": cityName}
	}
	return map[string]any{
		"firstName": candidate.FirstName, "lastName": candidate.LastName,
		"gender": candidate.Gender, "age": ageOn(time.Now().UTC(), candidate.DateOfBirth.Time),
		"nationalities": candidate.Nationalities, "origin": candidate.Origin,
		"country": candidate.Country, "city": city,
	}
}

// SetBasics answers PUT /api/v1/profile/basics.
func SetBasics(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// An answer that is left out or null becomes "" here.
		var body struct {
			FirstName, LastName, Origin, Country, CityID string
			Nationalities                                []string
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			firstName, lastName := strings.TrimSpace(body.FirstName), strings.TrimSpace(body.LastName)
			const nameProblem = "Please enter a name of up to 50 letters."
			if !isName(firstName) {
				return wrongAnswer{"firstName", nameProblem}
			}
			if lastName != "" && !isName(lastName) {
				return wrongAnswer{"lastName", nameProblem}
			}
			if !areNationalities(body.Nationalities) {
				return wrongAnswer{"nationalities", "Please choose 1 to 5 countries."}
			}
			if body.Origin != "" && !countries[body.Origin] {
				return wrongAnswer{"origin", "Please choose one of the options."}
			}
			if err := checkCountry(ctx, tx, body.Country, candidate); err != nil {
				return err
			}
			cityID, err := checkCity(ctx, tx, body.CityID, body.Country, candidate)
			if err != nil {
				return err
			}
			return db.New(tx).SaveBasics(ctx, db.SaveBasicsParams{
				ID:            candidate.ID,
				FirstName:     pgtype.Text{String: firstName, Valid: true},
				LastName:      pgtype.Text{String: lastName, Valid: lastName != ""},
				Nationalities: body.Nationalities,
				Origin:        pgtype.Text{String: body.Origin, Valid: body.Origin != ""},
				Country:       pgtype.Text{String: body.Country, Valid: true},
				CityID:        cityID,
			})
		})
	}
}

// isName says whether a text can be a first name or a surname. Letters of every
// alphabet are fine, and so are the other characters that names have, as in
// "Noor-ul-Ain", "D'Souza" and "M. Ali".
func isName(name string) bool {
	hasLetter := false
	// Go idea: going through a text gives one "rune" at a time, which is a whole
	// character, also when it takes several bytes, as in Urdu.
	for _, char := range name {
		if unicode.IsLetter(char) {
			hasLetter = true
		} else if !unicode.IsMark(char) && !strings.ContainsRune(" -.'’", char) { // a mark is an accent or a vowel sign
			return false
		}
	}
	return hasLetter && utf8.RuneCountInString(name) <= 50
}

// areNationalities says whether these are 1 to 5 different, real countries.
func areNationalities(codes []string) bool {
	for i, code := range codes {
		if !countries[code] || slices.Contains(codes[:i], code) {
			return false
		}
	}
	return len(codes) >= 1 && len(codes) <= 5
}

// checkCountry refuses a country that is not open. The one the candidate already
// has stays allowed, so closing a country doesn't lock anyone out of their profile.
func checkCountry(ctx context.Context, tx pgx.Tx, country string, candidate db.Candidate) error {
	if candidate.Country.Valid && country == candidate.Country.String {
		return nil
	}
	open, err := settings.OpenMarkets(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Contains(open, country) {
		return wrongAnswer{"country", "Ejaab is not available in your country yet."}
	}
	return nil
}

// checkCity finds the chosen city, which must be in the chosen country. A hidden
// city is only allowed if the candidate already has it.
func checkCity(ctx context.Context, tx pgx.Tx, text, country string, candidate db.Candidate) (pgtype.UUID, error) {
	wrong := wrongAnswer{"cityId", "Please choose a city from the list."}
	var id pgtype.UUID
	if id.Scan(text) != nil { // not written like an ID
		return id, wrong
	}
	city, err := db.New(tx).GetCity(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, wrong
	}
	if err != nil {
		return id, err
	}
	if city.Country != country || (city.Hidden && id != candidate.CityID) {
		return id, wrong
	}
	return id, nil
}
