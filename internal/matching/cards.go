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

// readCards returns the cards of these candidates as verified users see them, in the same
// order. A card has the age, never the date of birth. A hidden answer is null, just like
// one that was never given.
func readCards(ctx context.Context, queries *db.Queries, bucket storage.Bucket, ids []pgtype.UUID) ([]map[string]any, error) {
	rows, err := queries.ListCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	cards := []map[string]any{} // not nil, so the apps never receive null
	for _, row := range rows {
		if row.FirstNameOnly {
			row.LastName = pgtype.Text{} // empty, so null in the JSON
		}
		if slices.Contains(row.HiddenFields, "residence") { // country and city together
			row.Country, row.City = pgtype.Text{}, pgtype.Text{}
		}
		if slices.Contains(row.HiddenFields, "profession") {
			row.Profession = pgtype.Text{}
		}
		var photo any // stays null in the JSON without a photo to show
		if row.PhotoID.Valid {
			link, err := bucket.Link(ctx, row.PhotoID.String())
			if err != nil {
				// Go idea: Join keeps both errors, so the cause is still in the log.
				return nil, errors.Join(errNoLink, err)
			}
			photo = map[string]any{"url": link, "blurred": false}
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
