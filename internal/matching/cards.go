package matching

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// errNoLink says that the photo storage did not answer.
var errNoLink = errors.New("photo link not made")

// listCards reads the cards of these candidates, in the same order, and empties what a
// person hides from verified users. So a hidden answer is null in the JSON, just like one
// that was never given.
func listCards(ctx context.Context, queries *db.Queries, ids []pgtype.UUID) ([]db.ListCardsRow, error) {
	rows, err := queries.ListCards(ctx, ids)
	for i := range rows {
		row := &rows[i] // the row itself, not a copy, so the changes stay
		if row.FirstNameOnly {
			row.LastName = pgtype.Text{} // empty, so null in the JSON
		}
		if slices.Contains(row.HiddenFields, "residence") { // country and city together
			row.Country, row.City = pgtype.Text{}, pgtype.Text{}
		}
		if slices.Contains(row.HiddenFields, "profession") {
			row.Profession = pgtype.Text{}
		}
	}
	return rows, err
}

// readBlurredCards returns all that unverified users see of these candidates: no name, no
// photo and no ID (DEC-054, DEC-179).
func readBlurredCards(ctx context.Context, queries *db.Queries, ids []pgtype.UUID) ([]map[string]any, error) {
	rows, err := listCards(ctx, queries, ids)
	if err != nil {
		return nil, err
	}
	cards := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		cards = append(cards, map[string]any{
			"age": profiles.AgeOn(time.Now().UTC(), row.DateOfBirth.Time), "city": row.City, "profession": row.Profession,
		})
	}
	return cards, nil
}

// readCards returns the cards of these candidates as verified users see them. A card has the
// age, never the date of birth.
func readCards(ctx context.Context, queries *db.Queries, bucket storage.Bucket, ids []pgtype.UUID) ([]map[string]any, error) {
	rows, err := listCards(ctx, queries, ids)
	if err != nil {
		return nil, err
	}
	cards := []map[string]any{}
	for _, row := range rows {
		var photo any // stays null in the JSON without a photo to show
		if row.PhotoID.Valid {
			file := row.PhotoID.String()
			if row.BlurUntilAccepted {
				file = profiles.BlurredCopy(row.PhotoID)
			}
			link, err := bucket.Link(ctx, file)
			if err != nil {
				// Go idea: Join keeps both errors, so the cause is still in the log.
				return nil, errors.Join(errNoLink, err)
			}
			photo = map[string]any{"url": link, "blurred": row.BlurUntilAccepted}
		}
		cards = append(cards, map[string]any{
			"id": row.ID, "firstName": row.FirstName, "lastName": row.LastName,
			"age":     profiles.AgeOn(time.Now().UTC(), row.DateOfBirth.Time),
			"country": row.Country, "city": row.City, "profession": row.Profession, "photo": photo,
		})
	}
	return cards, nil
}

// writeCardsError answers when readCards returned an error.
func writeCardsError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoLink) {
		profiles.WriteStorageError(w, "photos of cards not shown", err)
		return
	}
	httpx.WriteServerError(w, "cards not read", err)
}
