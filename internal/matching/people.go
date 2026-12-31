package matching

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// person is a candidate as one viewer may see them: everything else is already empty.
type person struct {
	db.Candidate
	city, profession pgtype.Text
	hidden           map[string]bool
	photos           []pgtype.UUID // only those that the viewer may see, the main photo first
	shortlisted      bool          // in the list of the viewer
	relation         string        // what there is between the two: Relation in openapi.yaml
}

// listPeople reads these candidates, in the same order, as a viewer may see them. Cards and
// profiles both use it. An empty viewerID gives what every verified user may see.
func listPeople(ctx context.Context, queries *db.Queries, viewerID pgtype.UUID, ids []pgtype.UUID) ([]person, error) {
	rows, err := queries.ListPeople(ctx, db.ListPeopleParams{ViewerID: viewerID, Ids: ids})
	if err != nil {
		return nil, err
	}
	choices, err := queries.ListFieldVisibility(ctx, ids)
	if err != nil {
		return nil, err
	}
	photos, err := queries.ListPhotosOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	// Go idea: append also works on a list that is not in the map yet, because that is empty.
	choicesOf := map[pgtype.UUID][]db.FieldVisibility{}
	for _, choice := range choices {
		choicesOf[choice.CandidateID] = append(choicesOf[choice.CandidateID], choice)
	}
	photosOf := map[pgtype.UUID][]db.ListPhotosOfRow{}
	for _, photo := range photos {
		photosOf[photo.CandidateID] = append(photosOf[photo.CandidateID], photo)
	}

	var people []person
	for _, row := range rows {
		one := person{Candidate: row.Candidate, city: row.City, profession: row.Profession, shortlisted: row.Shortlisted, relation: row.Relation}
		one.hidden = profiles.HideAnswers(&one.Candidate, choicesOf[row.Candidate.ID], row.ViewerIsSelected)
		if one.hidden["residence"] {
			one.city = pgtype.Text{} // empty, so null in the JSON
		}
		if one.hidden["profession"] {
			one.profession = pgtype.Text{}
		}
		one.photos = shownPhotos(row.Candidate, photosOf[row.Candidate.ID], row.ViewerIsSelected)
		people = append(people, one)
	}
	return people, nil
}

// shownPhotos returns the photos that a viewer may see: the album and the photo must both
// allow it. While the candidate blurs their photos, one without a blurred copy is left out.
func shownPhotos(candidate db.Candidate, photos []db.ListPhotosOfRow, selected bool) []pgtype.UUID {
	var shown []pgtype.UUID
	for _, photo := range photos {
		if profiles.MaySee(candidate.AlbumVisibility, selected) &&
			(!photo.Visibility.Valid || profiles.MaySee(photo.Visibility.String, selected)) &&
			(photo.HasBlurredCopy || !candidate.BlurUntilAccepted) {
			shown = append(shown, photo.ID)
		}
	}
	return shown
}

// errNoLink says that the photo storage did not answer.
var errNoLink = errors.New("photo link not made")

// photo returns one of the person's photos for the JSON, with a link to the blurred copy if
// they blur their photos.
func (p person) photo(ctx context.Context, bucket storage.Bucket, id pgtype.UUID) (map[string]any, error) {
	file := id.String()
	if p.BlurUntilAccepted {
		file = profiles.BlurredCopy(id)
	}
	link, err := bucket.Link(ctx, file)
	if err != nil {
		// Go idea: Join keeps both errors, so the cause is still in the log.
		return nil, errors.Join(errNoLink, err)
	}
	return map[string]any{"url": link, "blurred": p.BlurUntilAccepted}, nil
}
