package matching

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// readBlurredCards returns all that unverified users see of these candidates: no name, no
// photo and no ID (DEC-054, DEC-179).
func readBlurredCards(ctx context.Context, queries *db.Queries, ids []pgtype.UUID) ([]map[string]any, error) {
	// No viewer: what is only for selected users stays hidden until the user is verified.
	people, err := listPeople(ctx, queries, pgtype.UUID{}, ids)
	if err != nil {
		return nil, err
	}
	cards := []map[string]any{} // not nil, so the apps never receive null
	for _, one := range people {
		cards = append(cards, map[string]any{
			"age": profiles.AgeOn(time.Now().UTC(), one.DateOfBirth.Time), "city": one.city, "profession": one.profession,
		})
	}
	return cards, nil
}

// ReadCards returns the cards of these candidates as a verified viewer sees them. A card has
// the age, never the date of birth.
func ReadCards(ctx context.Context, queries *db.Queries, bucket storage.Bucket, viewerID pgtype.UUID, ids []pgtype.UUID) ([]map[string]any, error) {
	people, err := listPeople(ctx, queries, viewerID, ids)
	if err != nil {
		return nil, err
	}
	return cardsOf(ctx, bucket, people)
}

// cardsOf makes one card for each person, in the same order.
func cardsOf(ctx context.Context, bucket storage.Bucket, people []person) ([]map[string]any, error) {
	cards := []map[string]any{}
	for _, one := range people {
		var photo any // stays null in the JSON without a photo to show
		if len(one.photos) > 0 {
			var err error
			if photo, err = one.photo(ctx, bucket, one.photos[0]); err != nil {
				return nil, err
			}
		}
		cards = append(cards, map[string]any{
			"id": one.ID, "firstName": one.FirstName, "lastName": one.LastName,
			"age":     profiles.AgeOn(time.Now().UTC(), one.DateOfBirth.Time),
			"country": one.Country, "city": one.city, "profession": one.profession, "photo": photo,
			"shortlisted": one.shortlisted, "relation": one.relation,
		})
	}
	return cards, nil
}

// WriteReadError answers when cards or a profile could not be read.
func WriteReadError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoLink) {
		profiles.WriteStorageError(w, "photos not shown", err)
		return
	}
	httpx.WriteServerError(w, "cards or profile not read", err)
}
