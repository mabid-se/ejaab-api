package admin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/verification"
)

const checksPageSize = 50

var (
	errAlreadyDecided = errors.New("another admin decided first")
	errDocumentUsed   = errors.New("the document belongs to another verified person")

	// documentNumber is a number without spaces and hyphens, in capitals.
	documentNumber = regexp.MustCompile(`^[A-Z0-9]{4,30}$`)
)

// listIdentityChecks answers GET /api/v1/admin/identity-checks.
func (s service) listIdentityChecks(w http.ResponseWriter, r *http.Request, _ db.GetLoggedInAdminRow) {
	page, ok := httpx.ReadPage(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	total, err := q.CountIdentityChecks(r.Context())
	if err != nil {
		httpx.WriteServerError(w, "identity checks not counted", err)
		return
	}
	rows, err := q.ListIdentityChecks(r.Context(), db.ListIdentityChecksParams{
		PageSize: checksPageSize, Skip: (page - 1) * checksPageSize,
	})
	if err != nil {
		httpx.WriteServerError(w, "identity checks not listed", err)
		return
	}
	list := []map[string]any{}
	for _, row := range rows {
		list = append(list, map[string]any{
			"id": row.ID, "kind": checkKind(row.IsRepresentative, row.IsChange, row.IsRenewal), "submittedAt": row.CreatedAt.Time.UTC(),
			"name": strings.TrimSpace(row.FirstName + " " + row.LastName.String),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data": list, "meta": map[string]int64{"page": page, "pageSize": checksPageSize, "total": total},
	})
}

// checkKind says whose check it is, as in openapi.yaml.
func checkKind(isRepresentative, isChange, isRenewal bool) string {
	if isChange {
		return "change"
	}
	if isRenewal {
		return "expiry"
	}
	if isRepresentative {
		return "representative"
	}
	return "first"
}

// targetOf names the person of a check in the audit log: the ID of the candidate, or the
// account of the representative.
func targetOf(check db.IdentityCheck) string {
	if check.RepresentativeID.Valid {
		return check.RepresentativeID.String()
	}
	return check.CandidateID.String()
}

// getIdentityCheck answers GET /api/v1/admin/identity-checks/{id}.
func (s service) getIdentityCheck(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readCheckID(w, r)
	if !ok {
		return
	}
	q := db.New(s.Pool)
	row, err := q.GetIdentityCheck(r.Context(), id)
	if err == nil && row.IdentityCheck.Status != "pending" {
		err = errAlreadyDecided
	}
	if err != nil {
		writeCheckError(w, id, err)
		return
	}
	check := row.IdentityCheck

	images := map[string]any{"back": nil, "mainPhoto": nil} // null, unless there is a file
	for _, image := range []struct {
		kind   string
		file   pgtype.UUID
		bucket storage.Bucket
	}{
		{"front", check.FrontFile, s.idImages}, {"back", check.BackFile, s.idImages},
		{"selfie", check.SelfieFile, s.idImages}, {"mainPhoto", row.MainPhoto, s.photos},
	} {
		if !image.file.Valid {
			continue
		}
		link, err := image.bucket.Link(r.Context(), image.file.String())
		if err != nil {
			writeUnavailable(w, "identity check", id, err)
			return
		}
		images[image.kind] = link
	}

	var current any // stays null in the JSON, unless there are new details to compare
	if row.IsChange {
		current = map[string]any{
			"firstName": row.LiveFirstName, "lastName": row.LiveLastName,
			"gender": row.LiveGender, "dateOfBirth": row.LiveDateOfBirth,
		}
	}

	// This comes before the answer, so nobody sees an ID without a record of it.
	err = q.AddAuditEntry(r.Context(), db.AddAuditEntryParams{
		AdminID: caller.ID, Action: identityViewed, Target: targetOf(check),
	})
	if err != nil {
		writeCheckError(w, id, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id": check.ID, "kind": checkKind(check.RepresentativeID.Valid, row.IsChange, row.IsRenewal), "submittedAt": check.CreatedAt.Time.UTC(),
		"candidateId": check.CandidateID, "representativeId": check.RepresentativeID,
		"document": map[string]any{"type": check.DocumentType, "country": check.DocumentCountry},
		"images":   images, "firstName": check.FirstName, "lastName": check.LastName,
		"gender": check.Gender, "dateOfBirth": check.DateOfBirth, "current": current,
	})
}

// approveIdentityCheck answers POST /api/v1/admin/identity-checks/{id}/approve.
func (s service) approveIdentityCheck(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readCheckID(w, r)
	if !ok {
		return
	}
	var body struct {
		DocumentNumber, ExpiresOn string
		NoExpiry                  bool
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	number := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(body.DocumentNumber))
	if !documentNumber.MatchString(number) {
		httpx.WriteFieldError(w, "documentNumber", "Please enter the document number, with only letters A to Z and digits.")
		return
	}
	expiresOn, problem := readExpiry(body.ExpiresOn, body.NoExpiry, time.Now())
	if problem != "" {
		httpx.WriteFieldError(w, "expiresOn", problem)
		return
	}
	if len(s.fingerprintKey) == 0 {
		writeUnavailable(w, "identity check", id, errors.New("ID_FINGERPRINT_KEY is missing: see .env.example"))
		return
	}

	var account pgtype.UUID  // the one to notify
	var unused []pgtype.UUID // the images that this approval replaces
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		check, err := lockOpenCheck(r.Context(), q, id)
		if err != nil {
			return err
		}
		fingerprint := s.fingerprint(check.DocumentType, check.DocumentCountry, number)
		if err := q.LockFingerprint(r.Context(), fingerprint); err != nil {
			return err
		}
		used, err := q.IsDocumentUsed(r.Context(), db.IsDocumentUsedParams{
			NumberFingerprint: fingerprint, CandidateID: check.CandidateID, RepresentativeID: check.RepresentativeID,
		})
		if err != nil {
			return err
		}
		if used {
			return errDocumentUsed
		}
		if unused, err = replacedFiles(r.Context(), q, check); err != nil {
			return err
		}
		if err := makeChangeLive(r.Context(), q, check); err != nil {
			return err
		}
		account, err = decide(r.Context(), q, check, "verified", identityApproved, db.DecideIdentityCheckParams{
			ID: id, Status: "approved", DecidedBy: caller.ID, ExpiresOn: expiresOn, NumberFingerprint: fingerprint,
		})
		return err
	})
	if err != nil {
		writeCheckError(w, id, err)
		return
	}
	for _, file := range unused {
		// The decision is saved, so a failure is only logged, and it goes on when the
		// dashboard hangs up.
		if err := s.idImages.Delete(context.WithoutCancel(r.Context()), file.String()); err != nil {
			slog.Error("replaced identity image not deleted", "file", file.String(), "error", err)
		}
	}
	s.notifier.Send(account, notify.ReviewUpdated)
	w.WriteHeader(http.StatusNoContent)
}

// replacedFiles lists the images of the check that was approved before this one, without
// those that this one uses too. Nobody needs them after the approval.
func replacedFiles(ctx context.Context, q *db.Queries, check db.IdentityCheck) ([]pgtype.UUID, error) {
	old, err := q.GetApprovedFiles(ctx, db.GetApprovedFilesParams{
		CandidateID: check.CandidateID, RepresentativeID: check.RepresentativeID,
	})
	if errors.Is(err, pgx.ErrNoRows) { // their first check
		return nil, nil
	}
	var files []pgtype.UUID
	for _, file := range []pgtype.UUID{old.FrontFile, old.BackFile, old.SelfieFile} {
		if file.Valid && file != check.FrontFile && file != check.BackFile && file != check.SelfieFile {
			files = append(files, file)
		}
	}
	return files, err
}

// makeChangeLive replaces the live details by the ones that the officer approved. It does
// nothing if this check was not about a change. The person is changed before the change is
// deleted: whoever saves a profile locks them in that order too, so nobody waits forever.
func makeChangeLive(ctx context.Context, q *db.Queries, check db.IdentityCheck) error {
	_, err := q.GetIdentityChange(ctx, db.GetIdentityChangeParams{
		CandidateID: check.CandidateID, RepresentativeID: check.RepresentativeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if check.RepresentativeID.Valid {
		err = q.MakeRepresentativeNameLive(ctx, check.ID)
	} else if err = q.MakeCandidateDetailsLive(ctx, check.ID); err == nil {
		err = q.RemoveWrongGenderPreferences(ctx, check.CandidateID)
	}
	if err != nil {
		return err
	}
	return deleteChange(ctx, q, check)
}

func deleteChange(ctx context.Context, q *db.Queries, check db.IdentityCheck) error {
	return q.DeleteIdentityChange(ctx, db.DeleteIdentityChangeParams{
		CandidateID: check.CandidateID, RepresentativeID: check.RepresentativeID,
	})
}

// readExpiry reads the last day on which a document is valid, or returns what is wrong.
// The date stays empty for a document that never expires.
func readExpiry(text string, noExpiry bool, now time.Time) (expiresOn pgtype.Date, problem string) {
	if noExpiry && text == "" {
		return pgtype.Date{}, ""
	}
	day, err := time.Parse(time.DateOnly, text)
	if err != nil || noExpiry {
		return pgtype.Date{}, "Please enter a date such as 2031-12-31, or choose that it has no expiry date."
	}
	// Dates are compared as texts, such as 2026-12-29, because day has no time of day.
	if text < now.UTC().Format(time.DateOnly) {
		return pgtype.Date{}, "This document has expired. Please reject it."
	}
	return pgtype.Date{Time: day, Valid: true}, ""
}

// fingerprint turns a document's number into bytes that can't be turned back. The same
// document always gives the same bytes. A plain hash would not be safe: there are few
// enough numbers to try them all. With the secret key, that is impossible.
func (s service) fingerprint(documentType, country, number string) []byte {
	mac := hmac.New(sha256.New, s.fingerprintKey)
	mac.Write([]byte(documentType + "|" + country + "|" + number))
	return mac.Sum(nil)
}

// rejectIdentityCheck answers POST /api/v1/admin/identity-checks/{id}/reject.
func (s service) rejectIdentityCheck(w http.ResponseWriter, r *http.Request, caller db.GetLoggedInAdminRow) {
	id, ok := readCheckID(w, r)
	if !ok {
		return
	}
	var body struct{ Reason string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	final, known := verification.RejectReasons[body.Reason]
	if !known {
		httpx.WriteFieldError(w, "reason", "Please choose a reason.")
		return
	}
	var account pgtype.UUID // the one to notify
	err := pgx.BeginFunc(r.Context(), s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		check, err := lockOpenCheck(r.Context(), q, id)
		if err != nil {
			return err
		}
		newStatus, err := q.GetIdentityStatus(r.Context(), id)
		if err != nil {
			return err
		}
		if final {
			newStatus = "rejected"
		} else if !profiles.WasVerified(newStatus) { // otherwise the old details stay verified
			newStatus = "resubmission_required"
		}
		account, err = decide(r.Context(), q, check, newStatus, identityRejected, db.DecideIdentityCheckParams{
			ID: id, Status: "rejected", DecidedBy: caller.ID, RejectReason: pgtype.Text{String: body.Reason, Valid: true},
		})
		if err != nil || !final {
			return err
		}
		// Nothing can be sent any more, so a change can't wait either. This comes last, as in
		// makeChangeLive.
		return deleteChange(r.Context(), q, check)
	})
	if err != nil {
		writeCheckError(w, id, err)
		return
	}
	s.notifier.Send(account, notify.ReviewUpdated)
	w.WriteHeader(http.StatusNoContent)
}

// lockOpenCheck reads a check that nobody has decided yet, and makes others wait.
func lockOpenCheck(ctx context.Context, q *db.Queries, id pgtype.UUID) (db.IdentityCheck, error) {
	check, err := q.LockIdentityCheck(ctx, id)
	if err == nil && check.Status != "pending" {
		err = errAlreadyDecided
	}
	return check, err
}

// decide saves a decision, the person's new status and the entry in the audit log. It
// returns the person's account, to notify once everything is saved.
func decide(ctx context.Context, q *db.Queries, check db.IdentityCheck, newStatus, action string, decision db.DecideIdentityCheckParams) (account pgtype.UUID, err error) {
	if err := q.DecideIdentityCheck(ctx, decision); err != nil {
		return account, err
	}
	if check.RepresentativeID.Valid {
		account = check.RepresentativeID // a representative's ID is the ID of their account
		err = q.SetRepresentativeStatus(ctx, db.SetRepresentativeStatusParams{AccountID: account, VerificationStatus: newStatus})
	} else {
		account, err = q.SetVerificationStatus(ctx, db.SetVerificationStatusParams{ID: check.CandidateID, VerificationStatus: newStatus})
	}
	if err != nil {
		return account, err
	}
	return account, q.AddAuditEntry(ctx, db.AddAuditEntryParams{
		AdminID: decision.DecidedBy, Action: action, Target: targetOf(check),
	})
}

// readCheckID reads the check's ID from the address. If it is wrong, it sends a 404
// error and returns false.
func readCheckID(w http.ResponseWriter, r *http.Request) (id pgtype.UUID, ok bool) {
	if id.Scan(r.PathValue("id")) != nil {
		writeCheckError(w, id, pgx.ErrNoRows)
		return id, false
	}
	return id, true
}

// writeCheckError answers when a check can't be shown or decided.
func writeCheckError(w http.ResponseWriter, id pgtype.UUID, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "Check not found.")
	case errors.Is(err, errAlreadyDecided):
		httpx.WriteError(w, http.StatusConflict, "This was already decided.")
	case errors.Is(err, errDocumentUsed):
		httpx.WriteError(w, http.StatusConflict, "This document is already used by another profile.")
	default:
		httpx.WriteServerError(w, "identity check failed", fmt.Errorf("check %s: %w", id, err))
	}
}

// writeUnavailable answers when R2 or the fingerprint key is not set up. what is the thing
// that the admin wanted to use, for the log.
func writeUnavailable(w http.ResponseWriter, what string, id pgtype.UUID, err error) {
	slog.Error(what+" not available", "id", id.String(), "error", err)
	httpx.WriteError(w, http.StatusServiceUnavailable, "This is not available right now. Please try again.")
}
