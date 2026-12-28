// Package verification holds what proves who a candidate is. An image of an ID or a
// selfie goes in, but no endpoint here ever gives one back.
package verification

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

const maxImagesPerDay = 30

var (
	documentTypes = []string{"passport", "national_id", "driving_licence"}
	// licenceCountries have no national ID card, so a driving licence is fine there
	// (DEC-097). M16-03 checks this list for each new market.
	licenceCountries = []string{"AU", "CA", "DK", "GB", "IE", "NZ", "US"}

	errNoDocument       = errors.New("this image needs another document, or none was chosen")
	errAlreadyVerified  = errors.New("the identity is already verified")
	errRejectedForGood  = errors.New("the identity was rejected for good")
	errTooManyNewImages = errors.New("too many new images in 24 hours")
)

// documentChanged is what the history of a profile says about a new document or image.
var documentChanged = profiles.Change{Action: "id_document_changed"}

// GetIdentity answers GET /api/v1/identity.
func GetIdentity(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			profiles.WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		files, err := readFiles(r.Context(), queries, profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "identity not read", err)
			return
		}
		var document any // stays null in the JSON until a document is chosen
		if files.DocumentType.Valid {
			document = map[string]any{"type": files.DocumentType, "country": files.DocumentCountry}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"document": document,
			"hasFront": files.FrontFile.Valid, "hasBack": files.BackFile.Valid, "hasSelfie": files.SelfieFile.Valid,
		})
	}
}

// SetDocument answers PUT /api/v1/identity/document.
func SetDocument(notifier notify.Service, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Type, Country string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		if field, problem := checkDocument(body.Type, body.Country); problem != "" {
			httpx.WriteFieldError(w, field, problem)
			return
		}
		var oldFront, oldBack pgtype.UUID
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.EditProfile, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			files, err := readFiles(ctx, db.New(tx), candidate.ID)
			if err != nil {
				return profiles.Change{}, err
			}
			if files.DocumentType.String == body.Type && files.DocumentCountry.String == body.Country {
				return profiles.Change{}, nil // the same document, so its images stay
			}
			if err := checkNewID(ctx, db.New(tx), candidate); err != nil {
				return profiles.Change{}, err
			}
			if oldFront, err = unlessInACheck(ctx, tx, candidate.ID, files.FrontFile); err != nil {
				return profiles.Change{}, err
			}
			if oldBack, err = unlessInACheck(ctx, tx, candidate.ID, files.BackFile); err != nil {
				return profiles.Change{}, err
			}
			files.FrontFile, files.BackFile = pgtype.UUID{}, pgtype.UUID{}
			files.DocumentType = pgtype.Text{String: body.Type, Valid: true}
			files.DocumentCountry = pgtype.Text{String: body.Country, Valid: true}
			return documentChanged, saveFiles(ctx, tx, files)
		})
		if err != nil {
			writeChangeError(w, r, notifier.Pool, accountID, err)
			return
		}
		deleteFile(r.Context(), bucket, oldFront)
		deleteFile(r.Context(), bucket, oldBack)
		w.WriteHeader(http.StatusNoContent)
	}
}

// checkDocument returns the wrong field and the message for it, or two empty texts.
func checkDocument(documentType, country string) (field, problem string) {
	const choose = "Please choose one of the options."
	switch {
	case !slices.Contains(documentTypes, documentType):
		return "type", choose
	case !profiles.IsCountry(country):
		return "country", choose
	case documentType == "driving_licence" && !slices.Contains(licenceCountries, country):
		return "type", "Please use a passport or national ID card."
	}
	return "", ""
}

// SetImage answers PUT /api/v1/identity/images/{kind}. The body is the picture itself.
func SetImage(notifier notify.Service, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		kind := r.PathValue("kind")
		if kind != "front" && kind != "back" && kind != "selfie" {
			httpx.WriteError(w, http.StatusNotFound, "Not found.")
			return
		}
		permission := profiles.EditProfile
		if kind == "selfie" {
			permission = profiles.OnlyCandidate
		}
		sent, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, profiles.MaxPhotoBytes))

		// The rules are checked first, because opening a picture is much more work.
		var before db.IdentityFile
		err := profiles.ChangeProfile(r.Context(), notifier.Pool, accountID, permission, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			var err error
			before, err = filesForNewImage(ctx, tx, candidate, kind)
			return err
		})
		if err != nil {
			writeChangeError(w, r, notifier.Pool, accountID, err)
			return
		}
		picture, err := profiles.CleanPhoto(sent)
		if readErr != nil || err != nil {
			httpx.WriteFieldError(w, "image", "Please take the picture again.")
			return
		}

		// NewV4 is random, so nobody can guess the name of a file.
		id := pgtype.UUID{Bytes: uuid.NewV4(), Valid: true}
		if err := bucket.SaveJPEG(r.Context(), id.String(), picture); err != nil {
			slog.Error("identity image not stored", "file", id.String(), "error", err)
			httpx.WriteError(w, http.StatusServiceUnavailable, "This is not available right now. Please try again.")
			return
		}

		// The file is stored now, so this also finishes when the phone hangs up.
		ctx := context.WithoutCancel(r.Context())
		var old pgtype.UUID
		err = profiles.ChangeAndRecord(ctx, notifier, accountID, permission, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			// Something may have changed while the file was stored, so check again.
			files, err := filesForNewImage(ctx, tx, candidate, kind)
			if err != nil {
				return profiles.Change{}, err
			}
			if kind != "selfie" && (files.DocumentType != before.DocumentType || files.DocumentCountry != before.DocumentCountry) {
				return profiles.Change{}, errNoDocument // this image shows the document from before
			}
			// Go idea: & gives the address of a value, and * uses what is at that
			// address. So this changes the right one of the three columns.
			column := map[string]*pgtype.UUID{
				"front": &files.FrontFile, "back": &files.BackFile, "selfie": &files.SelfieFile,
			}[kind]
			if old, err = unlessInACheck(ctx, tx, candidate.ID, *column); err != nil {
				return profiles.Change{}, err
			}
			*column = id
			files.SentAt = append(files.SentAt, pgtype.Timestamptz{Time: time.Now(), Valid: true})
			if kind == "selfie" { // it is not part of the ID document
				return profiles.Change{}, saveFiles(ctx, tx, files)
			}
			return documentChanged, saveFiles(ctx, tx, files)
		})
		if err != nil {
			deleteFile(ctx, bucket, id) // without a row, nothing would ever delete this file
			writeChangeError(w, r, notifier.Pool, accountID, err)
			return
		}
		deleteFile(ctx, bucket, old)
		w.WriteHeader(http.StatusNoContent)
	}
}

// filesForNewImage reads what a candidate has sent, or returns an error if they
// can't send this image now.
func filesForNewImage(ctx context.Context, tx pgx.Tx, candidate db.Candidate, kind string) (db.IdentityFile, error) {
	queries := db.New(tx)
	if err := checkNewID(ctx, queries, candidate); err != nil {
		return db.IdentityFile{}, err
	}
	files, err := readFiles(ctx, queries, candidate.ID)
	if err != nil {
		return files, err
	}
	if kind != "selfie" && !files.DocumentType.Valid || kind == "back" && files.DocumentType.String == "passport" {
		return files, errNoDocument
	}
	dayAgo := time.Now().Add(-24 * time.Hour)
	files.SentAt = slices.DeleteFunc(files.SentAt, func(sent pgtype.Timestamptz) bool { return sent.Time.Before(dayAgo) })
	if len(files.SentAt) >= maxImagesPerDay {
		return files, errTooManyNewImages
	}
	return files, nil
}

// checkNewID returns an error if a candidate can't send another document or image,
// because an officer is checking them now, or has verified them or rejected them for good.
func checkNewID(ctx context.Context, queries *db.Queries, candidate db.Candidate) error {
	inReview, err := queries.HasPendingCheck(ctx, candidate.ID)
	switch {
	case err != nil:
		return err
	case inReview:
		return profiles.ErrInReview
	case candidate.VerificationStatus == "verified":
		return errAlreadyVerified
	case candidate.VerificationStatus == "rejected":
		return errRejectedForGood
	}
	return nil
}

// unlessInACheck returns a file that is being replaced, so that it can be deleted. It
// returns nothing if a check still needs the file.
func unlessInACheck(ctx context.Context, tx pgx.Tx, candidateID, file pgtype.UUID) (pgtype.UUID, error) {
	needed, err := db.New(tx).IsFileInACheck(ctx, db.IsFileInACheckParams{CandidateID: candidateID, File: file})
	if err != nil || needed {
		return pgtype.UUID{}, err
	}
	return file, nil
}

// readFiles reads what a candidate has sent. Without a row, everything is empty.
func readFiles(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID) (db.IdentityFile, error) {
	files, err := queries.GetIdentityFiles(ctx, candidateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.IdentityFile{CandidateID: candidateID, SentAt: []pgtype.Timestamptz{}}, nil
	}
	return files, err
}

func saveFiles(ctx context.Context, tx pgx.Tx, files db.IdentityFile) error {
	return db.New(tx).SaveIdentityFiles(ctx, db.SaveIdentityFilesParams{
		CandidateID: files.CandidateID, DocumentType: files.DocumentType, DocumentCountry: files.DocumentCountry,
		FrontFile: files.FrontFile, BackFile: files.BackFile, SelfieFile: files.SelfieFile, SentAt: files.SentAt,
	})
}

// deleteFile deletes an image that is no longer used, if there is one. The change is
// already saved, so a failure is only logged, and it goes on when the phone hangs up.
func deleteFile(ctx context.Context, bucket storage.Bucket, file pgtype.UUID) {
	if !file.Valid {
		return
	}
	if err := bucket.Delete(context.WithoutCancel(ctx), file.String()); err != nil {
		slog.Error("unused identity image not deleted", "file", file.String(), "error", err)
	}
}

// writeChangeError answers when a change was refused or failed.
func writeChangeError(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, err error) {
	switch {
	case errors.Is(err, profiles.ErrOnlyCandidate):
		httpx.WriteError(w, http.StatusForbidden, "Only the candidate can take the selfie.")
	case errors.Is(err, errNoDocument):
		httpx.WriteError(w, http.StatusConflict, "Please choose your document first.")
	case errors.Is(err, errAlreadyVerified):
		httpx.WriteError(w, http.StatusConflict, "Your identity is already verified.")
	case errors.Is(err, errRejectedForGood):
		httpx.WriteError(w, http.StatusConflict, "Your identity could not be verified. Please contact support.")
	case errors.Is(err, errTooManyNewImages):
		httpx.WriteError(w, http.StatusTooManyRequests, "Too many pictures today. Please try again tomorrow.")
	default:
		profiles.WriteChangeError(w, r, pool, accountID, err)
	}
}
