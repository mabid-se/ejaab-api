package verification

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// A representative proves their own identity here. It is never the candidate's: that one
// has the addresses under /api/v1/identity.

// GetOwnIdentity answers GET /api/v1/representative/identity.
func GetOwnIdentity(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		own, hasName, err := readOwn(r.Context(), queries, accountID)
		if err != nil {
			writeChangeError(w, r, pool, accountID, err)
			return
		}
		files, err := readFiles(r.Context(), queries, own)
		if err != nil {
			httpx.WriteServerError(w, "own identity not read", err)
			return
		}
		// Without a check, newest stays empty: its reason is then null in the JSON.
		newest, err := queries.GetNewestCheck(r.Context(), db.GetNewestCheckParams{RepresentativeID: accountID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteServerError(w, "own identity check not read", err)
			return
		}
		answer := describeFiles(files)
		answer["status"] = own.status
		answer["inReview"] = newest.Status == "pending"
		answer["reason"] = newest.RejectReason
		answer["final"] = RejectReasons[newest.RejectReason.String]
		answer["documentExpiresOn"] = own.document.ExpiresOn
		answer["identityChange"] = describeChange(own)
		answer["canSubmit"] = checkOwnSubmission(own, hasName, files) == nil
		httpx.WriteJSON(w, http.StatusOK, answer)
	}
}

// SetOwnDocument answers PUT /api/v1/representative/identity/document.
func SetOwnDocument(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return setDocument(pool, bucket, ofRepresentative(pool))
}

// SetOwnImage answers PUT /api/v1/representative/identity/images/{kind}.
func SetOwnImage(pool *pgxpool.Pool, bucket storage.Bucket) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return setImage(pool, bucket, ofRepresentative(pool))
}

// SubmitOwn answers POST /api/v1/representative/identity/submit.
func SubmitOwn(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		// The account is locked meanwhile, so a second submission waits and then finds that
		// there is nothing left to send.
		err := accounts.AsRepresentative(r.Context(), pool, accountID, func(queries *db.Queries) error {
			own, hasName, err := readOwn(r.Context(), queries, accountID)
			if err != nil {
				return err
			}
			files, err := readFiles(r.Context(), queries, own)
			if err != nil {
				return err
			}
			if err := checkOwnSubmission(own, hasName, files); err != nil {
				return err
			}
			if err := queries.AddRepresentativeCheck(r.Context(), accountID); err != nil {
				return err
			}
			if profiles.WasVerified(own.status) { // the old name stays live and verified
				return nil
			}
			return queries.SetRepresentativeStatus(r.Context(), db.SetRepresentativeStatusParams{
				AccountID: accountID, VerificationStatus: "pending",
			})
		})
		writeSubmitted(w, r, pool, accountID, err)
	}
}

// checkOwnSubmission returns an error if a representative can't send their ID now.
func checkOwnSubmission(own person, hasName bool, files db.IdentityFile) error {
	switch {
	case own.status == "rejected":
		return errRejectedForGood
	case !needsIdentityCheck(own, files) && !waitsForNewDocument(own):
		return errNothingToSubmit
	case !hasName:
		return accounts.ErrNoOwnName
	}
	if missing := missingFiles(own, files); len(missing) > 0 {
		return missing
	}
	return nil
}

// ofRepresentative changes a representative's own identity. Nobody else can do that, so the
// permission makes no difference. It is not in the history of a profile either, because the
// candidate and the other representatives read that.
func ofRepresentative(pool *pgxpool.Pool) changer {
	return func(ctx context.Context, accountID pgtype.UUID, _ string, save func(context.Context, *db.Queries, person) (profiles.Change, error)) error {
		return accounts.AsRepresentative(ctx, pool, accountID, func(queries *db.Queries) error {
			own, _, err := readOwn(ctx, queries, accountID)
			if err != nil {
				return err
			}
			_, err = save(ctx, queries, own)
			return err
		})
	}
}

// readOwn reads a representative, and whether they have saved their name. It returns an
// error if the user is not a representative.
func readOwn(ctx context.Context, queries *db.Queries, accountID pgtype.UUID) (own person, hasName bool, err error) {
	row, err := queries.GetOwnVerification(ctx, accountID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return own, false, accounts.ErrAccountDeleted
	case err != nil:
		return own, false, err
	case row.Type.String != "representative":
		return own, false, accounts.ErrNotRepresentative
	}
	own, err = readPerson(ctx, queries, person{representativeID: accountID, status: row.VerificationStatus})
	return own, row.HasName, err
}
