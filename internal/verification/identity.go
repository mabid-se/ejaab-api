// Package verification holds what proves who a candidate or a representative is. An image
// of an ID or a selfie goes in, but no endpoint here ever gives one back.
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

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/auth"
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

// person is whose identity it is: a candidate or a representative. The ID of the other one
// stays empty, so the two never mix.
type person struct {
	candidateID, representativeID pgtype.UUID
	status                        string // the verification status
	inReview                      bool   // an officer still has to decide

	// The changed name, gender or date of birth that is not live yet. It is nil without one.
	change *db.GetIdentityChangeRow
	// The ID document that was approved last. It is empty before the first approval.
	document db.GetCurrentDocumentRow
}

// readPerson adds to a person whether a check is open, the approved document, and the
// change that waits.
func readPerson(ctx context.Context, queries *db.Queries, who person) (person, error) {
	var err error
	who.inReview, err = queries.HasPendingCheck(ctx, db.HasPendingCheckParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID,
	})
	if err != nil {
		return who, err
	}
	who.document, err = queries.GetCurrentDocument(ctx, db.GetCurrentDocumentParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return who, err
	}
	change, err := queries.GetIdentityChange(ctx, db.GetIdentityChangeParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return who, nil
	}
	who.change = &change
	return who, err
}

func readCandidate(ctx context.Context, queries *db.Queries, candidate db.Candidate) (person, error) {
	return readPerson(ctx, queries, person{candidateID: candidate.ID, status: candidate.VerificationStatus})
}

// changer runs a change to somebody's identity, in one transaction. There is one for the
// candidate's identity and one for the representative's own, so everything else is shared.
//
// Go idea: a function can have a type with a name, and be passed on like any other value.
type changer func(
	ctx context.Context, accountID pgtype.UUID, permission string,
	save func(ctx context.Context, queries *db.Queries, who person) (profiles.Change, error),
) error

// ofCandidate changes the identity of a candidate. Their representative needs the permission.
func ofCandidate(notifier notify.Service) changer {
	return func(ctx context.Context, accountID pgtype.UUID, permission string, save func(context.Context, *db.Queries, person) (profiles.Change, error)) error {
		return profiles.ChangeAndRecord(ctx, notifier, accountID, permission, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			who, err := readCandidate(ctx, db.New(tx), candidate)
			if err != nil {
				return profiles.Change{}, err
			}
			return save(ctx, db.New(tx), who)
		})
	}
}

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
		files, err := readFiles(r.Context(), queries, person{candidateID: profile.Candidate.ID})
		if err != nil {
			httpx.WriteServerError(w, "identity not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, describeFiles(files))
	}
}

// describeFiles says what was sent, without the names of the files.
func describeFiles(files db.IdentityFile) map[string]any {
	var document any // stays null in the JSON until a document is chosen
	if files.DocumentType.Valid {
		document = map[string]any{"type": files.DocumentType, "country": files.DocumentCountry}
	}
	return map[string]any{
		"document": document,
		"hasFront": files.FrontFile.Valid, "hasBack": files.BackFile.Valid, "hasSelfie": files.SelfieFile.Valid,
	}
}

// SetDocument answers PUT /api/v1/identity/document.
func SetDocument(notifier notify.Service, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return setDocument(notifier.Pool, bucket, ofCandidate(notifier))
}

func setDocument(pool *pgxpool.Pool, bucket storage.Bucket, change changer) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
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
		err := change(r.Context(), accountID, profiles.EditProfile, func(ctx context.Context, queries *db.Queries, who person) (profiles.Change, error) {
			files, err := readFiles(ctx, queries, who)
			if err != nil {
				return profiles.Change{}, err
			}
			if files.DocumentType.String == body.Type && files.DocumentCountry.String == body.Country {
				return profiles.Change{}, nil // the same document, so its images stay
			}
			if err := checkNewID(who); err != nil {
				return profiles.Change{}, err
			}
			if oldFront, err = unlessInACheck(ctx, queries, who, files.FrontFile); err != nil {
				return profiles.Change{}, err
			}
			if oldBack, err = unlessInACheck(ctx, queries, who, files.BackFile); err != nil {
				return profiles.Change{}, err
			}
			files.FrontFile, files.BackFile = pgtype.UUID{}, pgtype.UUID{}
			files.DocumentType = pgtype.Text{String: body.Type, Valid: true}
			files.DocumentCountry = pgtype.Text{String: body.Country, Valid: true}
			return documentChanged, saveFiles(ctx, queries, files)
		})
		if err != nil {
			writeChangeError(w, r, pool, accountID, err)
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
	return setImage(notifier.Pool, bucket, ofCandidate(notifier))
}

func setImage(pool *pgxpool.Pool, bucket storage.Bucket, change changer) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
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
		err := change(r.Context(), accountID, permission, func(ctx context.Context, queries *db.Queries, who person) (profiles.Change, error) {
			var err error
			before, err = filesForNewImage(ctx, queries, who, kind)
			return profiles.Change{}, err
		})
		if err != nil {
			writeChangeError(w, r, pool, accountID, err)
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
		err = change(ctx, accountID, permission, func(ctx context.Context, queries *db.Queries, who person) (profiles.Change, error) {
			// Something may have changed while the file was stored, so check again.
			files, err := filesForNewImage(ctx, queries, who, kind)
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
			if old, err = unlessInACheck(ctx, queries, who, *column); err != nil {
				return profiles.Change{}, err
			}
			*column = id
			files.SentAt = append(files.SentAt, pgtype.Timestamptz{Time: time.Now(), Valid: true})
			if kind == "selfie" { // it is not part of the ID document
				return profiles.Change{}, saveFiles(ctx, queries, files)
			}
			return documentChanged, saveFiles(ctx, queries, files)
		})
		if err != nil {
			deleteFile(ctx, bucket, id) // without a row, nothing would ever delete this file
			writeChangeError(w, r, pool, accountID, err)
			return
		}
		deleteFile(ctx, bucket, old)
		w.WriteHeader(http.StatusNoContent)
	}
}

// filesForNewImage reads what someone has sent, or returns an error if they
// can't send this image now.
func filesForNewImage(ctx context.Context, queries *db.Queries, who person, kind string) (db.IdentityFile, error) {
	if err := checkNewID(who); err != nil {
		return db.IdentityFile{}, err
	}
	files, err := readFiles(ctx, queries, who)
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

// checkNewID returns an error if someone can't send another document or image,
// because an officer is checking them now, or has verified them or rejected them for good.
// A verified person can send one with a changed name, gender or date of birth, or when the
// approved document expires soon.
func checkNewID(who person) error {
	switch {
	case who.inReview:
		return profiles.ErrInReview
	case who.status == "verified" && who.change == nil && !who.document.CanRenew:
		return errAlreadyVerified
	case who.status == "rejected":
		return errRejectedForGood
	}
	return nil
}

// unlessInACheck returns a file that is being replaced, so that it can be deleted. It
// returns nothing if a check still needs the file.
func unlessInACheck(ctx context.Context, queries *db.Queries, who person, file pgtype.UUID) (pgtype.UUID, error) {
	needed, err := queries.IsFileInACheck(ctx, db.IsFileInACheckParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID, File: file,
	})
	if err != nil || needed {
		return pgtype.UUID{}, err
	}
	return file, nil
}

// readFiles reads what someone has sent. Without a row, everything is empty.
func readFiles(ctx context.Context, queries *db.Queries, who person) (db.IdentityFile, error) {
	files, err := queries.GetIdentityFiles(ctx, db.GetIdentityFilesParams{
		CandidateID: who.candidateID, RepresentativeID: who.representativeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.IdentityFile{
			CandidateID: who.candidateID, RepresentativeID: who.representativeID, SentAt: []pgtype.Timestamptz{},
		}, nil
	}
	return files, err
}

func saveFiles(ctx context.Context, queries *db.Queries, files db.IdentityFile) error {
	return queries.SaveIdentityFiles(ctx, db.SaveIdentityFilesParams{
		CandidateID: files.CandidateID, RepresentativeID: files.RepresentativeID,
		DocumentType: files.DocumentType, DocumentCountry: files.DocumentCountry,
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
	case errors.Is(err, accounts.ErrNotRepresentative), errors.Is(err, accounts.ErrNoOwnName):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, accounts.ErrAccountDeleted):
		auth.WriteLogInAgain(w)
	case errors.Is(err, errNoChange):
		httpx.WriteError(w, http.StatusConflict, "There is no change to cancel.")
	case errors.Is(err, errNothingToSubmit):
		httpx.WriteError(w, http.StatusConflict, "There is nothing to submit.")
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
