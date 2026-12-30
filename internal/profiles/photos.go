package profiles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/settings"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// ListPhotos answers GET /api/v1/profile/photos.
func ListPhotos(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		photos, err := queries.ListPhotos(r.Context(), profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "photos not read", err)
			return
		}
		list := []map[string]any{} // not nil, so the apps never receive null
		for _, photo := range photos {
			link, err := bucket.Link(r.Context(), photo.ID.String())
			if err != nil {
				WriteStorageError(w, "photo link not made", err)
				return
			}
			list = append(list, map[string]any{
				"id": photo.ID, "url": link,
				"visibility":    photoVisibility(profile.Candidate.AlbumVisibility, photo.Visibility),
				"waitingAsMain": photo.WaitingAsMain,
			})
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": list, "meta": map[string]int{"page": 1, "pageSize": len(list), "total": len(list)},
		})
	}
}

// AddPhoto answers POST /api/v1/profile/photos. The body is the picture itself.
func AddPhoto(notifier notify.Service, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// Reading stops with an error at the limit, so a huge file can't fill the memory.
		sent, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPhotoBytes))
		// The limits are checked first, because opening a picture is much more work.
		if err := ChangeProfile(r.Context(), notifier.Pool, accountID, UploadPhotos, checkRoomForPhoto); err != nil {
			WriteChangeError(w, r, notifier.Pool, accountID, err)
			return
		}
		if readErr != nil {
			WriteChangeError(w, r, notifier.Pool, accountID, photoProblem)
			return
		}
		picture, err := CleanPhoto(sent)
		if err != nil {
			WriteChangeError(w, r, notifier.Pool, accountID, err)
			return
		}

		// NewV4 is random, so nobody can guess the name of a file.
		id := pgtype.UUID{Bytes: uuid.NewV4(), Valid: true}
		if err := bucket.SaveJPEG(r.Context(), id.String(), picture); err != nil {
			WriteStorageError(w, "photo not stored", err)
			return
		}
		link, err := bucket.Link(r.Context(), id.String())
		if err != nil {
			WriteStorageError(w, "photo link not made", err)
			return
		}

		// The file is stored now, so this also finishes when the phone hangs up.
		// Go idea: a context tells work to stop, for example when the user is gone.
		// WithoutCancel makes a copy that doesn't.
		ctx := context.WithoutCancel(r.Context())
		var visibility string
		err = ChangeAndRecord(ctx, notifier, accountID, UploadPhotos, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error) {
			// Another photo may have taken the last place while this one was stored.
			if err := checkRoomForPhoto(ctx, tx, candidate); err != nil {
				return Change{}, err
			}
			visibility = candidate.AlbumVisibility // a new photo follows the album
			return Change{Action: "photo_added"}, db.New(tx).AddPhoto(ctx, db.AddPhotoParams{ID: id, CandidateID: candidate.ID})
		})
		if err != nil {
			// Without a row, nothing would ever delete this file.
			if err := bucket.Delete(ctx, id.String()); err != nil {
				slog.Error("file of a refused photo not deleted", "file", id.String(), "error", err)
			}
			WriteChangeError(w, r, notifier.Pool, accountID, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "url": link, "visibility": visibility, "waitingAsMain": false})
	}
}

const (
	MaxPhotoBytes      = 3 << 20 // 3 MB
	minPhotoSide       = 400     // pixels
	maxPhotoSide       = 4096
	maxNewPhotosPerDay = 30
)

var (
	errNoSuchPhoto      = errors.New("the profile has no photo with this ID")
	errTooManyNewPhotos = errors.New("too many new photos in 24 hours")

	photoProblem = wrongAnswer{"photo", "Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high."}
)

// checkRoomForPhoto returns an error if the candidate can't add a photo now.
func checkRoomForPhoto(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
	// This limit comes first: otherwise someone removes a photo to make room, and
	// then still can't add one.
	added, err := db.New(tx).CountNewPhotos(ctx, candidate.ID)
	if err != nil {
		return err
	}
	if added >= maxNewPhotosPerDay {
		return errTooManyNewPhotos
	}
	limit, err := settings.MaxPhotos(ctx, tx)
	if err != nil {
		return err
	}
	photos, err := db.New(tx).ListPhotos(ctx, candidate.ID)
	if err != nil {
		return err
	}
	if len(photos) >= limit {
		return conflict(fmt.Sprintf("You can have up to %d photos. Please remove one first.", limit))
	}
	return nil
}

// onePhoto lets one picture be opened at a time. A big one can need 200 MB of
// memory for a moment, so many together could stop the server.
//
// Go idea: a Mutex is a lock. Lock waits until nobody else has it.
var onePhoto sync.Mutex

// CleanPhoto checks a picture and saves it again as a new JPEG. The new file has
// only the picture itself, not the hidden data, such as where it was taken.
func CleanPhoto(sent []byte) ([]byte, error) {
	// The size is read first, without opening the whole picture.
	size, err := jpeg.DecodeConfig(bytes.NewReader(sent))
	if err != nil || min(size.Width, size.Height) < minPhotoSide || max(size.Width, size.Height) > maxPhotoSide {
		return nil, photoProblem
	}
	onePhoto.Lock()
	defer onePhoto.Unlock()
	picture, err := jpeg.Decode(bytes.NewReader(sent))
	if err != nil {
		return nil, photoProblem
	}
	var clean bytes.Buffer
	// Quality 90 of 100: people don't see the difference, and the file stays small.
	if err := jpeg.Encode(&clean, picture, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return clean.Bytes(), nil
}

// OrderPhotos answers PUT /api/v1/profile/photos/order.
func OrderPhotos(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			IDs       []string
			Confirmed bool // the user saw the warning
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveChange(w, r, notifier, accountID, UploadPhotos, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error) {
			photos, err := db.New(tx).ListPhotos(ctx, candidate.ID)
			if err != nil {
				return Change{}, err
			}
			wrong := wrongAnswer{"ids", "Please list each photo once."}
			if len(body.IDs) != len(photos) {
				return Change{}, wrong
			}
			var order []pgtype.UUID
			for _, text := range body.IDs {
				var id pgtype.UUID
				isThis := func(photo db.ListPhotosRow) bool { return photo.ID == id }
				if id.Scan(text) != nil || !slices.ContainsFunc(photos, isThis) || slices.Contains(order, id) {
					return Change{}, wrong
				}
				order = append(order, id)
			}
			asked := false
			if isLive(candidate) && order[0] != photos[0].ID {
				if asked, err = askForMainPhoto(ctx, db.New(tx), candidate, photos, order[0], body.Confirmed); err != nil {
					return Change{}, err
				}
				// Until a moderator approves it, the current main photo stays first.
				main := photos[0].ID
				order = slices.DeleteFunc(order, func(id pgtype.UUID) bool { return id == main })
				order = slices.Insert(order, 0, main)
			}
			same := slices.EqualFunc(order, photos, func(id pgtype.UUID, photo db.ListPhotosRow) bool { return photo.ID == id })
			if same && !asked {
				return Change{}, nil
			}
			return Change{Action: "photos_reordered"}, db.New(tx).OrderPhotos(ctx, db.OrderPhotosParams{CandidateID: candidate.ID, Ids: order})
		})
	}
}

// askForMainPhoto sends a photo to a moderator, who decides whether it becomes the main one.
// It replaces an earlier request, and returns false if this photo already waits.
func askForMainPhoto(
	ctx context.Context, queries *db.Queries, candidate db.Candidate, photos []db.ListPhotosRow, wanted pgtype.UUID, confirmed bool,
) (asked bool, err error) {
	waiting := slices.IndexFunc(photos, func(photo db.ListPhotosRow) bool { return photo.WaitingAsMain })
	if waiting >= 0 && photos[waiting].ID == wanted {
		return false, nil
	}
	if !confirmed {
		return false, errMainPhotoNotConfirmed
	}
	if waiting >= 0 {
		err := queries.CancelMainPhoto(ctx, db.CancelMainPhotoParams{CandidateID: candidate.ID, PhotoID: photos[waiting].ID})
		if err != nil {
			return false, err
		}
	}
	return true, queries.AskForMainPhoto(ctx, db.AskForMainPhotoParams{CandidateID: candidate.ID, PhotoID: wanted})
}

// DeletePhoto answers DELETE /api/v1/profile/photos/{id}.
func DeletePhoto(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		saveChange(w, r, notifier, accountID, UploadPhotos, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error) {
			var id pgtype.UUID
			if id.Scan(r.PathValue("id")) != nil { // not written like an ID
				return Change{}, errNoSuchPhoto
			}
			if isLive(candidate) {
				if err := checkNotMainPhoto(ctx, tx, candidate, id); err != nil {
					return Change{}, err
				}
			}
			removed, err := db.New(tx).RemovePhoto(ctx, db.RemovePhotoParams{ID: id, CandidateID: candidate.ID})
			if err == nil && removed == 0 {
				return Change{}, errNoSuchPhoto
			}
			if err != nil {
				return Change{}, err
			}
			err = db.New(tx).CancelMainPhoto(ctx, db.CancelMainPhotoParams{CandidateID: candidate.ID, PhotoID: id})
			return Change{Action: "photo_removed"}, err
		})
	}
}

// checkNotMainPhoto refuses the main photo, which a live profile can't be without.
func checkNotMainPhoto(ctx context.Context, tx pgx.Tx, candidate db.Candidate, id pgtype.UUID) error {
	photos, err := db.New(tx).ListPhotos(ctx, candidate.ID)
	if err != nil || len(photos) == 0 || photos[0].ID != id {
		return err
	}
	if len(photos) == 1 {
		return conflict("Your profile needs at least one photo.")
	}
	return conflict("Please choose another main photo first.")
}

// SetPhotoVisibility answers PUT /api/v1/profile/photos/{id}/visibility.
func SetPhotoVisibility(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// null follows the album, which can open the photo. So a missing answer must
		// not count as null: it keeps this empty text, which is refused below.
		noAnswer := ""
		body := struct{ Visibility *string }{&noAnswer}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			var own pgtype.Text // empty follows the album
			if body.Visibility != nil {
				own = pgtype.Text{String: *body.Visibility, Valid: true}
				if !slices.Contains(visibilityLevels, own.String) {
					return wrongAnswer{"visibility", optionProblem}
				}
				if photoVisibility(candidate.AlbumVisibility, own) != own.String {
					return wrongAnswer{"visibility", "A photo can't be more open than your album."}
				}
			}
			var id pgtype.UUID
			if id.Scan(r.PathValue("id")) != nil { // not written like an ID
				return errNoSuchPhoto
			}
			saved, err := db.New(tx).SavePhotoVisibility(ctx, db.SavePhotoVisibilityParams{
				ID: id, CandidateID: candidate.ID, Visibility: own,
			})
			if err == nil && saved == 0 {
				return errNoSuchPhoto
			}
			return err
		})
	}
}

// photoVisibility returns who sees a photo: the stricter of the album's level and
// the photo's own level (DEC-013). A photo without its own level follows the album.
func photoVisibility(album string, own pgtype.Text) string {
	if own.Valid && slices.Index(visibilityLevels, own.String) > slices.Index(visibilityLevels, album) {
		return own.String
	}
	return album
}

// WriteStorageError logs why the file storage failed and asks the user to try again.
func WriteStorageError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "error", err)
	httpx.WriteError(w, http.StatusServiceUnavailable, "Photos are not available right now. Please try again.")
}
