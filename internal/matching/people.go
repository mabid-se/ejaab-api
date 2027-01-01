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
		viewer := profiles.Viewer{Selected: row.ViewerIsSelected, Connected: row.Relation == "connected"}
		if viewer.Connected {
			one.BlurUntilAccepted = false // their photos are clear for this viewer
		}
		one.hidden = profiles.HideAnswers(&one.Candidate, choicesOf[row.Candidate.ID], viewer)
		if one.hidden["residence"] {
			one.city = pgtype.Text{} // empty, so null in the JSON
		}
		if one.hidden["profession"] {
			one.profession = pgtype.Text{}
		}
		one.photos = shownPhotos(one.Candidate, photosOf[row.Candidate.ID], viewer)
		people = append(people, one)
	}
	return people, nil
}

// shownPhotos returns the photos that a viewer may see: the album and the photo must both
// allow it. While the candidate blurs their photos, one without a blurred copy is left out.
func shownPhotos(candidate db.Candidate, photos []db.ListPhotosOfRow, viewer profiles.Viewer) []pgtype.UUID {
	var shown []pgtype.UUID
	for _, photo := range photos {
		if viewer.MaySee(candidate.AlbumVisibility) &&
			(!photo.Visibility.Valid || viewer.MaySee(photo.Visibility.String)) &&
			(photo.HasBlurredCopy || !candidate.BlurUntilAccepted) {
			shown = append(shown, photo.ID)
		}
	}
	return shown
}

// ErrNoLink says that the photo storage did not answer.
var ErrNoLink = errors.New("photo link not made")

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
		return nil, errors.Join(ErrNoLink, err)
	}
	return map[string]any{"url": link, "blurred": p.BlurUntilAccepted}, nil
}

// ReadChatReaders returns who else can read the chats of each of these candidates: "wali",
// "representative" or both, never a name (FR-PRV-041).
func ReadChatReaders(ctx context.Context, queries *db.Queries, ids []pgtype.UUID) (map[pgtype.UUID][]string, error) {
	rows, err := queries.ListChatReaders(ctx, ids)
	if err != nil {
		return nil, err
	}
	readersOf := map[pgtype.UUID][]string{}
	for _, id := range ids {
		readersOf[id] = []string{} // not nil, so the apps never receive null
	}
	for _, row := range rows {
		readersOf[row.CandidateID] = append(readersOf[row.CandidateID], row.Reader)
	}
	return readersOf, nil
}
